// Package stackfile reads envstack.yaml and the compose files it sits on,
// checks them, resolves ${...} references and works out the start order.
// It starts nothing.
package stackfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/tools"
	"github.com/JustinTurkaly/proofstack/schema"
	envschema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

// DefaultName is the stack file a command reads when it isn't told which.
const DefaultName = "envstack.yaml"

// File is a checked stack file.
type File struct {
	Path string `json:"-"` // as given
	Dir  string `json:"-"` // the repo root: where the stack file is

	Version      int                    `json:"version"`
	Name         string                 `json:"name"`
	Compose      StrList                `json:"compose"`
	Dependencies map[string]*Dependency `json:"dependencies"`
	Services     map[string]*Service    `json:"services"`
	Surfaces     map[string]*Surface    `json:"surfaces"`
	Data         *Data                  `json:"data"`
	Outputs      map[string]string      `json:"outputs"`
	Profiles     map[string]*Requires   `json:"profiles"`
	Tools        map[string]*tools.Pin  `json:"tools"`

	// ComposeServices are the services the compose files define, merged.
	ComposeServices map[string]*ComposeService `json:"-"`
	// Warnings are things that won't stop a start but likely matter.
	Warnings []Problem `json:"-"`

	lines         lines
	fromGenerated bool // Compose is the file Envstack wrote (UseGenerated)
}

// Dependency is a compose service the stack needs.
type Dependency struct {
	URL      string         `json:"url"`
	AdminURL string         `json:"admin_url"`
	Wait     string         `json:"wait"` // healthy (default) or completed
	Mock     map[string]any `json:"mock"`
	Stub     map[string]any `json:"stub"`
	Preset   string         `json:"preset"`
	Image    string         `json:"image"`
	Ports    []any          `json:"ports"`
	// The rest only matter in generated mode, where they go into the
	// compose file Envstack writes.
	Version     string         `json:"version"`
	Env         map[string]any `json:"env"`
	Volumes     []string       `json:"volumes"`
	Command     StrList        `json:"command"`
	Healthcheck *Check         `json:"healthcheck"`
	DependsOn   []string       `json:"depends_on"`
	Native      *Native        `json:"native"`
}

// Native is how the native driver runs a dependency as a local process.
type Native struct {
	// Recipe runs a well-known server (postgres, redis, pulsar, wiremock)
	// without a run: command of your own; see envstack/recipe.
	Recipe string         `json:"recipe"`
	Run    StrList        `json:"run"` // one string runs with sh -c
	Env    map[string]any `json:"env"`
	Dir    string         `json:"dir"`
	Ready  *Check         `json:"ready"`
	Setup  []StrList      `json:"setup"`
	// Init runs before the process starts, such as a recipe's initdb.
	// Recipes set it; a stack file can't.
	Init []StrList `json:"-"`
}

// Service is one of the repo's own programs, run on the host.
type Service struct {
	Go         string          `json:"go"`
	Command    StrList         `json:"command"`
	Port       int             `json:"port"`
	Needs      []string        `json:"needs"`
	Env        map[string]any  `json:"env"`
	Ready      *Check          `json:"ready"`
	BuildFirst *BuildFirst     `json:"build_first"`
	Config     json.RawMessage `json:"config"`
	Mock       map[string]any  `json:"mock"`
	Stub       map[string]any  `json:"stub"`
	OpenAPI    string          `json:"openapi"`
}

// Check says how to tell that a part is ready.
type Check struct {
	HTTP     string  `json:"http,omitempty"` // a path or URL, optionally after a method: POST /ping
	Expect   *Expect `json:"expect,omitempty"`
	TCP      bool    `json:"tcp,omitempty"`
	Command  StrList `json:"command,omitempty"`
	Interval string  `json:"interval,omitempty"`
	Timeout  string  `json:"timeout,omitempty"`
}

// BuildFirst is a step to run before building a service, like npm ci.
type BuildFirst struct {
	Dir string `json:"dir,omitempty"`
	Run string `json:"run"`
}

// Surface is what a person or a test uses from outside.
type Surface struct {
	URL    string         `json:"url"`
	Checks []SurfaceCheck `json:"checks"`
}

// SurfaceCheck is one check on a surface.
type SurfaceCheck struct {
	HTTP   string  `json:"http,omitempty"`
	Expect *Expect `json:"expect,omitempty"`
	Hurl   string  `json:"hurl,omitempty"`
}

// Expect is what an http check wants back: a status (any 2xx or 3xx for
// a ready check, any 2xx for a surface check when unset) and body text.
type Expect struct {
	Status       int    `json:"status,omitempty"`
	BodyContains string `json:"body_contains,omitempty"`
}

// SplitMethod splits "POST /ping" into POST and /ping. A check with no
// method is a GET.
func SplitMethod(http string) (method, target string) {
	// Upper case only, as the schema has it.
	if m, t, ok := strings.Cut(strings.TrimSpace(http), " "); ok {
		switch m {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
			return m, strings.TrimSpace(t)
		}
	}
	return "GET", strings.TrimSpace(http)
}

// Data names the dataset up loads.
type Data struct {
	Default string `json:"default"`
}

// Requires is a profile, or a plan's requires block.
type Requires struct {
	Stack     string            `json:"stack,omitempty"`
	Profile   string            `json:"profile,omitempty"`
	UnderTest any               `json:"under_test,omitempty"`
	Modes     map[string]string `json:"modes,omitempty"`
	Dataset   string            `json:"dataset,omitempty"`
	Surfaces  []string          `json:"surfaces,omitempty"`
}

// StrList is a string or a list of strings.
type StrList []string

// UnmarshalJSON takes "a" or ["a", "b"].
func (s *StrList) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*s = StrList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*s = many
	return nil
}

// Problem is one thing wrong with a stack or compose file.
type Problem struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Path    string `json:"path,omitempty"` // JSON path in the stack file, like $.services.api
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

func (p Problem) String() string {
	loc := p.File
	if p.Line > 0 {
		loc = fmt.Sprintf("%s:%d", p.File, p.Line)
	}
	if p.Path != "" {
		loc += " " + p.Path
	}
	return fmt.Sprintf("%s: %s (fix: %s)", loc, p.Message, p.Fix)
}

// Error is a stack file that can't be used, with every problem found.
type Error struct {
	Problems []Problem
}

func (e *Error) Error() string {
	if len(e.Problems) == 1 {
		return e.Problems[0].String()
	}
	return fmt.Sprintf("%d problems, first: %s", len(e.Problems), e.Problems[0])
}

// NotFoundError is a stack file that isn't there.
type NotFoundError struct{ Path string }

func (e *NotFoundError) Error() string { return "no stack file at " + e.Path }

// Load reads and checks a stack file and the compose files it names. It
// returns an *Error listing every problem, or a *NotFoundError.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, &NotFoundError{Path: path}
	}
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	f := &File{Path: path, Dir: filepath.Dir(abs)}
	name := filepath.Base(path)
	fail := func(ps ...Problem) error { return &Error{Problems: ps} }

	v, l, err := parseYAML(b)
	if err != nil {
		return nil, fail(Problem{File: name, Line: yamlLine(err), Message: "isn't valid YAML: " + yamlMessage(err),
			Fix: "fix the YAML at that line; envstack schema stack shows the shape"})
	}
	if v == nil {
		return nil, fail(Problem{File: name, Line: 1, Message: "is empty", Fix: "start with version: 1 and name:; envstack schema stack shows the rest"})
	}
	f.lines = l
	doc, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	sb, err := envschema.Raw(envschema.Stack)
	if err != nil {
		return nil, err
	}
	errs, err := schema.ValidateWith(sb, doc)
	if err != nil {
		return nil, err
	}
	if len(errs) > 0 {
		return nil, fail(f.schemaProblems(name, errs)...)
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	if err := dec.Decode(f); err != nil {
		return nil, fail(Problem{File: name, Line: 1, Message: err.Error(), Fix: "compare the file with envstack schema stack"})
	}

	var ps []Problem
	ps = append(ps, f.checkNames(name)...)
	ps = append(ps, f.checkMode(name)...)
	composeOK := true
	if cp := f.loadCompose(name); len(cp) > 0 {
		ps, composeOK = append(ps, cp...), false
	}
	ps = append(ps, f.checkNeeds(name)...)
	ps = append(ps, f.checkModes(name)...)
	ps = append(ps, f.checkConfigs(name)...)
	ps = append(ps, f.checkNative(name)...)
	if composeOK {
		// References to published ports mean nothing until the compose
		// files read cleanly.
		ps = append(ps, f.checkRefs(name)...)
	}
	if len(ps) == 0 {
		if _, cyc := f.order(); cyc != nil {
			ps = append(ps, Problem{File: name, Line: f.lines.at("$.services." + cyc[0] + ".needs"), Path: "$.services." + cyc[0] + ".needs",
				Message: "needs form a cycle: " + strings.Join(cyc, " → "),
				Fix:     "take one of these out of the needs it's in, so something can start first"})
		}
	}
	if len(ps) > 0 {
		sortProblems(ps)
		return nil, fail(ps...)
	}
	return f, nil
}

// Line returns the stack file line of a JSON path, or of its nearest parent.
func (f *File) Line(path string) int { return f.lines.at(path) }

func (f *File) schemaProblems(name string, errs []schema.Error) []Problem {
	out := make([]Problem, 0, len(errs))
	for _, e := range errs {
		out = append(out, Problem{File: name, Line: f.lines.at(e.Path), Path: e.Path, Message: e.Message, Fix: e.Fix})
	}
	return out
}

// checkMode stops a file that mixes the layered and generated ways.
func (f *File) checkMode(name string) []Problem {
	var ps []Problem
	for _, n := range sortedKeys(f.Dependencies) {
		d := f.Dependencies[n]
		if len(f.Compose) > 0 && (d.Image != "" || d.Preset != "") {
			p := "$.dependencies." + n
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "has image or preset, but the stack file also names a compose file",
				Fix:     "define " + n + " in the compose file and keep only url here, or drop compose: to have Envstack write the compose file"})
		}
		gen := d.Version != "" || len(d.Env) > 0 || len(d.Volumes) > 0 || len(d.Command) > 0 || d.Healthcheck != nil || len(d.DependsOn) > 0
		if gen && d.Image == "" && d.Preset == "" {
			p := "$.dependencies." + n
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "sets parts of a container (version, env, volumes, command, healthcheck or depends_on) but has no image or preset",
				Fix:     "add preset: or image:, or move those settings to the compose file that defines " + n})
		}
		if d.Version != "" && d.Image != "" {
			p := "$.dependencies." + n + ".version"
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "is set with image:, which already names the tag",
				Fix:     "put the tag in image: (like postgres:16) and drop version:, or use preset: with version:"})
		}
		for i, o := range d.DependsOn {
			if dd := f.Dependencies[o]; dd == nil || (dd.Image == "" && dd.Preset == "") {
				p := fmt.Sprintf("$.dependencies.%s.depends_on[%d]", n, i)
				ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
					Message: fmt.Sprintf("names %q, which isn't a dependency with an image or preset", o),
					Fix:     fixName(o, sortedKeys(f.Dependencies))})
			}
		}
		if d.Healthcheck != nil && (d.Image != "" || d.Preset != "") {
			if _, err := healthcheck(d.Healthcheck, presets[d.Preset], f.DepPorts(n)); err != nil {
				p := "$.dependencies." + n + ".healthcheck"
				ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p, Message: err.Error(),
					Fix: "give http: with a path, tcp: true, or command:, and list the port under ports:"})
			}
		}
		if d.Image != "" || d.Preset != "" {
			for _, k := range sortedKeys(d.Env) {
				if _, err := composeValue(plainValue(d.Env[k])); err != nil {
					p := "$.dependencies." + n + ".env." + k
					ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p, Message: err.Error(),
						Fix: "use a plain value or ${env.NAME}; the compose file can't know other parts' hosts and ports"})
				}
			}
		}
		if len(f.Compose) == 0 && d.Image == "" && d.Preset == "" && d.Mock == nil {
			p := "$.dependencies." + n
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "has nothing to run: no image or preset, and the stack file names no compose file",
				Fix:     "add preset: (postgres, pulsar, aerospike, redis or wiremock) or image:, or name the compose file that defines " + n + " with compose:"})
		}
	}
	return ps
}

// reserved are names a component can't have, since references use them.
var reserved = []string{"env", "host", "port"}

// checkNames stops components named like reference keywords, and a name
// used for both a dependency and a service.
func (f *File) checkNames(name string) []Problem {
	var ps []Problem
	for _, kind := range []string{"dependencies", "services"} {
		names := sortedKeys(f.Dependencies)
		if kind == "services" {
			names = sortedKeys(f.Services)
		}
		for _, n := range names {
			p := "$." + kind + "." + n
			if contains(reserved, n) {
				ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
					Message: fmt.Sprintf("is named %q, which references use for something else", n),
					Fix:     "pick another name; env, host and port are taken"})
			}
			if kind == "services" && f.Dependencies[n] != nil {
				ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
					Message: fmt.Sprintf("%q is both a dependency and a service", n),
					Fix:     "give the service or the dependency another name, so ${" + n + ".url} means one thing"})
			}
		}
	}
	return ps
}

func (f *File) checkNeeds(name string) []Problem {
	var ps []Problem
	for _, s := range sortedKeys(f.Services) {
		for i, n := range f.Services[s].Needs {
			if f.Dependencies[n] != nil || f.Services[n] != nil {
				continue
			}
			p := fmt.Sprintf("$.services.%s.needs[%d]", s, i)
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: fmt.Sprintf("needs %q, which is neither a dependency nor a service", n),
				Fix:     fixName(n, f.partNames())})
		}
	}
	return ps
}

// partNames lists every dependency and service.
func (f *File) partNames() []string {
	out := append(sortedKeys(f.Dependencies), sortedKeys(f.Services)...)
	sort.Strings(out)
	return out
}

// Generated reports whether the stack file defines its dependencies
// itself instead of naming a compose file.
func (f *File) Generated() bool { return len(f.Compose) == 0 && len(f.Dependencies) > 0 }

// order returns the services in start order, each after what it needs,
// ties broken by name. If needs form a cycle it returns the cycle.
func (f *File) order() ([]string, []string) {
	const (
		todo = iota
		doing
		done
	)
	state := map[string]int{}
	var out, stack []string
	var cycle []string
	var visit func(n string) bool
	visit = func(n string) bool {
		switch state[n] {
		case done:
			return true
		case doing:
			i := len(stack) - 1
			for i > 0 && stack[i] != n {
				i--
			}
			cycle = append(append([]string{}, stack[i:]...), n)
			return false
		}
		state[n] = doing
		stack = append(stack, n)
		needs := append([]string{}, f.Services[n].Needs...)
		sort.Strings(needs)
		for _, m := range needs {
			if f.Services[m] == nil {
				continue // a dependency: those all start first
			}
			if !visit(m) {
				return false
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = done
		out = append(out, n)
		return true
	}
	for _, n := range sortedKeys(f.Services) {
		if !visit(n) {
			return nil, cycle
		}
	}
	return out, nil
}

func sortProblems(ps []Problem) {
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].File != ps[j].File {
			return ps[i].File < ps[j].File
		}
		return ps[i].Line < ps[j].Line
	})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

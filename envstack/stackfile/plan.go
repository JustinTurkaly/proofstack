package stackfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/run"
)

// DefaultHost is where every part listens and is reached.
const DefaultHost = "127.0.0.1"

// PlanOptions decide what Plan can't read from the files.
type PlanOptions struct {
	Instance string // default "main"
	Host     string // default 127.0.0.1
	// FreePort returns a free host port. Services without a fixed port and
	// parts Envstack starts itself get one.
	FreePort func() (int, error)
	// PublishedPort returns the host port Compose published for a
	// dependency's container port, when the stack is already up. Without it
	// Plan uses the fixed ports in the compose file and marks the rest as
	// picked at start.
	PublishedPort func(dep string, container int) (int, bool)
	// AutoPorts gives every part a free port, fixed ones included, so
	// two instances of one stack can run side by side. Compose
	// dependencies then get their host ports from Compose; the
	// instance's override file clears the fixed ones.
	AutoPorts bool
	// LookupEnv reads ${env.NAME}; default os.LookupEnv.
	LookupEnv func(string) (string, bool)
	// Reveal keeps secret-looking values in the plan. Only the code that
	// starts processes sets it; printed plans never do.
	Reveal bool
	// Env is the shape to start: which parts, in which modes. Nil means
	// every part (File.Everything).
	Env *Environment
}

// Plan is a stack file resolved for one instance: what starts, in which
// order, on which ports, with which settings.
type Plan struct {
	Stack        string            `json:"stack"`
	Instance     string            `json:"instance"`
	Project      string            `json:"project"` // the Compose project name
	Mode         string            `json:"mode"`    // layered or generated
	Compose      []string          `json:"compose,omitempty"`
	Dependencies []*PlannedDep     `json:"dependencies"`
	Services     []*PlannedService `json:"services"` // in start order
	Surfaces     []*PlannedSurface `json:"surfaces"`
	Outputs      map[string]string `json:"outputs"`
	Environment  *Environment      `json:"environment"`
	Warnings     []Problem         `json:"warnings"`
}

// MockService is the Compose service name of the WireMock that stands in
// for a part.
func MockService(part string) string { return "envstack-mock-" + part }

// WireMockImage is the image every mock runs.
const WireMockImage = "wiremock/wiremock:3.9.1"

// PlannedDep is a dependency as it will run.
type PlannedDep struct {
	Name     string         `json:"name"`
	Mode     string         `json:"mode"` // real, mock or stub
	Wait     string         `json:"wait"` // healthy, completed or started
	Reason   string         `json:"reason,omitempty"`
	Mock     string         `json:"mock,omitempty"` // the WireMock folder, as mock
	Stub     string         `json:"stub,omitempty"` // set, tcp or http, as stub
	Port     int            `json:"port,omitempty"` // the mock's or the stub listener's host port
	URL      string         `json:"url,omitempty"`
	AdminURL string         `json:"admin_url,omitempty"`
	Ports    map[string]int `json:"ports,omitempty"` // container port to host port; 0 until Compose picks it
}

// PlannedService is one of the repo's own programs as it will run.
type PlannedService struct {
	Name       string            `json:"name"`
	Step       int               `json:"step"` // 1 starts first; services on the same step can start together
	Mode       string            `json:"mode"`
	Reason     string            `json:"reason,omitempty"`
	Mock       string            `json:"mock,omitempty"`  // the WireMock folder, as mock
	Stub       string            `json:"stub,omitempty"`  // set, tcp or http, as stub
	Build      string            `json:"build,omitempty"` // the Go package to build
	Command    []string          `json:"command"`
	Dir        string            `json:"dir"`
	BuildFirst *BuildFirst       `json:"build_first,omitempty"`
	Port       int               `json:"port"`
	PortFixed  bool              `json:"port_fixed"`
	URL        string            `json:"url"`
	Needs      []string          `json:"needs"`
	Env        map[string]string `json:"env"`
	// Unset are env keys left out because they point at a part that has
	// no address here, like a stub that only sets config keys.
	Unset []string `json:"unset,omitempty"`
	Ready Check    `json:"ready"`
	// ReadyDir is where the ready command runs when it isn't Dir: a
	// service run from its own folder is still checked from its own.
	ReadyDir string         `json:"ready_dir,omitempty"`
	Config   *PlannedConfig `json:"config,omitempty"`
}

// PlannedConfig is a config file Envstack writes for a service.
type PlannedConfig struct {
	From string         `json:"from"` // the repo's file it starts from
	Out  string         `json:"out"`  // the file Envstack writes, from the stack file's folder
	Pass map[string]any `json:"pass"`
	Set  map[string]any `json:"set"`
	// Kept are keys left at their committed value because they point at
	// a part with no address here.
	Kept   []string `json:"kept,omitempty"`
	Header string   `json:"-"`
}

// PlannedSurface is a surface with its url resolved.
type PlannedSurface struct {
	Name   string         `json:"name"`
	URL    string         `json:"url"`
	Checks []SurfaceCheck `json:"checks"`
}

// Unresolved marks a port Compose picks when the stack starts.
const Unresolved = "<picked at start>"

// Plan resolves the stack file for one instance.
func (f *File) Plan(o PlanOptions) (*Plan, error) {
	if o.Instance == "" {
		o.Instance = "main"
	}
	if o.Host == "" {
		o.Host = DefaultHost
	}
	if o.LookupEnv == nil {
		o.LookupEnv = os.LookupEnv
	}
	if o.FreePort == nil {
		o.FreePort = func() (int, error) { return 0, fmt.Errorf("no free port picker") }
	}
	p := &Plan{Stack: f.Name, Instance: o.Instance, Project: f.Name + "-" + o.Instance,
		Mode: "layered", Compose: f.Compose, Outputs: map[string]string{}, Warnings: append([]Problem{}, f.Warnings...)}
	if f.Generated() || f.fromGenerated {
		p.Mode = "generated"
	}
	if o.Env == nil {
		o.Env = f.Everything()
	}
	p.Environment = o.Env
	p.Warnings = append(p.Warnings, o.Env.Warnings...)
	r := &resolver{f: f, o: o, deps: map[string]*PlannedDep{}, svcs: map[string]*PlannedService{}}
	var err error

	// Dependencies: their ports first, since everything else refers to them.
	for _, n := range sortedKeys(f.Dependencies) {
		ch := o.Env.Part(n)
		if ch == nil {
			continue
		}
		d := f.Dependencies[n]
		pd := &PlannedDep{Name: n, Mode: ch.Mode, Reason: ch.Reason, Wait: "healthy", Ports: map[string]int{}}
		if d.Wait != "" {
			pd.Wait = d.Wait
		}
		if cs := f.ComposeServices[n]; cs != nil && pd.Wait == "healthy" && !cs.Healthcheck {
			pd.Wait = "started"
		}
		switch ch.Mode {
		case Mock:
			pd.Mock, pd.Wait = f.MockDir(n), "started"
			if pd.Port, err = o.FreePort(); err != nil {
				return nil, fmt.Errorf("can't find a free port for %s's mock: %w", n, err)
			}
			// WireMock answers on every container port the stack file
			// names, so ${dep.port.N} and a url built from it still work.
			pd.Ports["8080"] = pd.Port
			for _, c := range f.DepPorts(n) {
				pd.Ports[strconv.Itoa(c)] = pd.Port
			}
		case Stub:
			pd.Stub, pd.Wait = ch.Stub, "started"
			if ch.Stub == "tcp" || ch.Stub == "http" {
				if pd.Port, err = o.FreePort(); err != nil {
					return nil, fmt.Errorf("can't find a free port for %s's stub: %w", n, err)
				}
			}
			// Every container port of a stubbed dependency is the one
			// listener; with set only, nothing listens.
			for _, c := range f.DepPorts(n) {
				pd.Ports[strconv.Itoa(c)] = pd.Port
			}
		default:
			for _, c := range f.DepPorts(n) {
				host, err := r.depPort(n, c, pd.Mode)
				if err != nil {
					return nil, err
				}
				pd.Ports[strconv.Itoa(c)] = host
			}
		}
		r.deps[n] = pd
		p.Dependencies = append(p.Dependencies, pd)
	}
	// Services: a port each.
	steps, err := f.steps(o.Env)
	if err != nil {
		return nil, err
	}
	for _, n := range sortedKeys(f.Services) {
		ch := o.Env.Part(n)
		if ch == nil {
			continue
		}
		s := f.Services[n]
		ps := &PlannedService{Name: n, Step: steps[n], Mode: ch.Mode, Reason: ch.Reason, Dir: ".", Needs: append([]string{}, s.Needs...),
			BuildFirst: s.BuildFirst, Env: map[string]string{}, Port: s.Port, PortFixed: s.Port != 0}
		if o.AutoPorts {
			ps.Port, ps.PortFixed = 0, false
		}
		switch ch.Mode {
		case Mock:
			ps.Mock, ps.Needs, ps.BuildFirst, ps.Port, ps.PortFixed = f.MockDir(n), nil, nil, 0, false
		case Stub:
			ps.Stub, ps.Needs, ps.BuildFirst, ps.Port, ps.PortFixed = ch.Stub, nil, nil, 0, false
		}
		sort.Strings(ps.Needs)
		if ps.Mode == Stub && ps.Stub == "set" {
			r.svcs[n] = ps // no port: nothing listens
			continue
		}
		if ps.Port == 0 {
			if ps.Port, err = o.FreePort(); err != nil {
				return nil, fmt.Errorf("can't find a free port for %s: %w", n, err)
			}
		}
		ps.URL = fmt.Sprintf("http://%s:%d", o.Host, ps.Port)
		if ps.Mode == Stub && ps.Stub == "tcp" {
			ps.URL = fmt.Sprintf("tcp://%s:%d", o.Host, ps.Port)
		}
		r.svcs[n] = ps
	}
	// Now every reference can resolve.
	for _, pd := range p.Dependencies {
		d := f.Dependencies[pd.Name]
		if pd.URL, err = r.resolve(pd.Name, true, d.URL); err != nil {
			return nil, err
		}
		if pd.AdminURL, err = r.resolve(pd.Name, true, d.AdminURL); err != nil {
			return nil, err
		}
		if pd.Mode == Mock {
			if pd.URL == "" {
				pd.URL = r.mockURL(pd)
			}
			pd.AdminURL = ""
		}
		if pd.Mode == Stub && pd.Port == 0 {
			pd.URL, pd.AdminURL = "", ""
		}
	}
	order, _ := f.order()
	for _, n := range order {
		s, ps := f.Services[n], r.svcs[n]
		if ps == nil {
			continue
		}
		if ps.Mode != Real {
			ps.Env = nil
			if ps.Mode == Mock {
				ps.Ready = Check{HTTP: ps.URL + "/__admin/health", Interval: "500ms", Timeout: "60s"}
			} else if ps.Port != 0 {
				ps.Ready = Check{TCP: true, Interval: "200ms", Timeout: "10s"}
			} else {
				ps.URL = ""
			}
			p.Services = append(p.Services, ps)
			continue
		}
		if s.Go != "" {
			ps.Build = s.Go
			ps.Command = []string{filepath.ToSlash(filepath.Join(".envstack", o.Instance, "bin", n))}
		}
		for _, c := range s.Command {
			v, err := r.resolve(n, false, c)
			if err != nil {
				return nil, err
			}
			ps.Command = append(ps.Command, r.mask("", v))
		}
		for _, k := range sortedKeys(s.Env) {
			v, err := r.resolve(n, false, fmt.Sprint(s.Env[k]))
			var na *noAddressError
			if errors.As(err, &na) {
				ps.Unset = append(ps.Unset, k)
				continue
			}
			if err != nil {
				return nil, err
			}
			ps.Env[k] = r.mask(k, v)
		}
		// A stub that sets keys: for a service with no config file, the
		// keys are environment variables.
		if len(s.Config) == 0 {
			for _, m := range ps.Needs {
				if c := o.Env.Part(m); c != nil && c.Mode == Stub {
					set, _ := f.StubSpec(m)
					for _, k := range sortedKeys(set) {
						if !reEnvName.MatchString(k) {
							p.Warnings = append(p.Warnings, Problem{File: filepath.Base(f.Path), Path: "$.dependencies." + m + ".stub.set." + k,
								Message: fmt.Sprintf("%s is stubbed with %s, which %s can't take as an environment variable, and %s has no config file", m, k, n, n),
								Fix:     "give " + n + " a config: block, or name the key like an environment variable (" + strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(k)) + ")"})
							continue
						}
						ps.Env[k] = r.mask(k, fmt.Sprint(set[k]))
					}
				}
			}
		}
		if ps.Ready, err = r.ready(n, s, ps); err != nil {
			return nil, err
		}
		if len(s.Config) > 0 {
			if ps.Config, err = r.config(n, s.Config); err != nil {
				return nil, err
			}
			ws, err := f.placeConfig(r, n, ps, o)
			if err != nil {
				return nil, err
			}
			p.Warnings = append(p.Warnings, ws...)
		}
		p.Services = append(p.Services, ps)
	}
	sort.SliceStable(p.Services, func(i, j int) bool { return p.Services[i].Step < p.Services[j].Step })
	for _, n := range o.Env.Surfaces {
		s := f.Surfaces[n]
		u, err := r.resolve("", false, s.URL)
		if err != nil {
			return nil, err
		}
		p.Surfaces = append(p.Surfaces, &PlannedSurface{Name: n, URL: r.mask("", u), Checks: s.Checks})
	}
	for _, n := range sortedKeys(f.Outputs) {
		v, err := r.resolve("", false, f.Outputs[n])
		var na *noAddressError
		if errors.As(err, &na) {
			continue // it points at a part that doesn't run here
		}
		if err != nil {
			return nil, err
		}
		p.Outputs[n] = r.mask(n, v)
	}
	for _, pd := range p.Dependencies {
		pd.URL, pd.AdminURL = r.mask("url", pd.URL), r.mask("admin_url", pd.AdminURL)
	}
	if p.Dependencies == nil {
		p.Dependencies = []*PlannedDep{}
	}
	if p.Services == nil {
		p.Services = []*PlannedService{}
	}
	if p.Surfaces == nil {
		p.Surfaces = []*PlannedSurface{}
	}
	return p, nil
}

// steps gives each service the earliest step it can start on: one more than
// the latest step of the services it needs.
func (f *File) steps(e *Environment) (map[string]int, error) {
	order, cyc := f.order()
	if cyc != nil {
		return nil, fmt.Errorf("needs form a cycle: %s", strings.Join(cyc, " → "))
	}
	steps := map[string]int{}
	for _, n := range order {
		st := 1
		if c := e.Part(n); c == nil || c.Mode != Real {
			steps[n] = st // a mock or stub needs nothing
			continue
		}
		for _, m := range f.Services[n].Needs {
			if c := e.Part(m); c == nil || c.Mode == Mock {
				continue // mocks start with the dependencies
			}
			if f.Services[m] != nil && steps[m]+1 > st {
				st = steps[m] + 1
			}
		}
		steps[n] = st
	}
	return steps, nil
}

type resolver struct {
	f    *File
	o    PlanOptions
	deps map[string]*PlannedDep
	svcs map[string]*PlannedService
}

func (r *resolver) depPort(dep string, container int, mode string) (int, error) {
	if r.o.PublishedPort != nil {
		if p, ok := r.o.PublishedPort(dep, container); ok {
			return p, nil
		}
	}
	if cs := r.f.ComposeServices[dep]; cs != nil {
		if r.o.AutoPorts {
			return 0, nil // the override clears the fixed port; Compose picks one
		}
		return cs.Ports[container], nil // 0: Compose picks it at start
	}
	if p := r.f.FixedDepPort(dep, container); p != 0 && !r.o.AutoPorts {
		return p, nil
	}
	if mode == "mock" || r.f.Generated() {
		return r.o.FreePort() // Envstack writes these into the Compose file it makes
	}
	return 0, nil
}

func (r *resolver) mockURL(pd *PlannedDep) string {
	if p := pd.Ports["8080"]; p != 0 {
		return fmt.Sprintf("http://%s:%d", r.o.Host, p)
	}
	return "http://" + r.o.Host + ":" + Unresolved
}

// resolve replaces the references in s. self is the component s belongs to.
func (r *resolver) resolve(self string, selfIsDep bool, s string) (string, error) {
	var firstErr error
	out := reRef.ReplaceAllStringFunc(s, func(m string) string {
		if m == "$${" {
			return "${"
		}
		ref, err := parseRef(m[2 : len(m)-1])
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return m
		}
		v, err := r.value(self, selfIsDep, ref)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		return v
	})
	return out, firstErr
}

func (r *resolver) value(self string, selfIsDep bool, ref Ref) (string, error) {
	port := func(p int) string {
		if p == 0 {
			return Unresolved
		}
		return strconv.Itoa(p)
	}
	switch {
	case ref.Field == "env":
		if v, ok := r.o.LookupEnv(ref.Env); ok && v != "" {
			return v, nil
		}
		if ref.Default != nil {
			return *ref.Default, nil
		}
		return "", &MissingEnvError{Name: ref.Env}
	case ref.Field == "host":
		return r.o.Host, nil
	}
	part := ref.Part
	if part == "" {
		part = self
	}
	if r.f.Dependencies[part] != nil || r.f.Services[part] != nil {
		d, s := r.deps[part], r.svcs[part]
		if (d == nil && s == nil) || (d != nil && d.Mode == Stub && d.Port == 0) || (s != nil && s.Mode == Stub && s.Port == 0) {
			if part != self {
				return "", &noAddressError{Part: part}
			}
		}
	}
	if d := r.deps[part]; d != nil {
		switch ref.Field {
		case "url":
			if d.Mode == Mock && d.URL == "" {
				return r.mockURL(d), nil
			}
			return d.URL, nil
		case "admin_url":
			return d.AdminURL, nil
		case "port":
			return port(d.Ports[strconv.Itoa(ref.Port)]), nil
		}
	}
	if s := r.svcs[part]; s != nil {
		switch ref.Field {
		case "url":
			return s.URL, nil
		case "port":
			return strconv.Itoa(s.Port), nil
		}
	}
	return "", fmt.Errorf("${%s} can't be resolved", ref.Raw)
}

// mask hides values whose names look secret, and passwords in URLs, unless
// the plan is for starting processes.
func (r *resolver) mask(name, v string) string {
	if r.o.Reveal {
		return v
	}
	if name != "" && run.SecretName(name) {
		return run.Masked
	}
	return maskURLPasswords(v)
}

// maskURLPasswords replaces the password in every scheme://user:pass@ in s.
func maskURLPasswords(s string) string {
	i := strings.Index(s, "://")
	if i < 0 {
		return s
	}
	rest := s[i+3:]
	at := strings.IndexByte(rest, '@')
	slash := strings.IndexAny(rest, "/?#")
	if at < 0 || (slash >= 0 && slash < at) {
		return s[:i+3] + maskURLPasswords(rest)
	}
	cred := rest[:at]
	if c := strings.IndexByte(cred, ':'); c >= 0 {
		cred = cred[:c+1] + run.Masked
	}
	return s[:i+3] + cred + "@" + maskURLPasswords(rest[at+1:])
}

func (r *resolver) ready(self string, s *Service, ps *PlannedService) (Check, error) {
	c := Check{TCP: true, Interval: "500ms", Timeout: "60s"}
	if s.Ready != nil {
		c = *s.Ready
		if c.Interval == "" {
			c.Interval = "500ms"
		}
		if c.Timeout == "" {
			c.Timeout = "60s"
		}
	}
	var err error
	method, target := SplitMethod(c.HTTP)
	if target, err = r.resolve(self, false, target); err != nil {
		return c, err
	}
	if strings.HasPrefix(target, "/") {
		target = ps.URL + target
	}
	target = r.mask("", target)
	c.HTTP = target
	if method != "GET" && target != "" {
		c.HTTP = method + " " + target
	}
	cmd := make(StrList, 0, len(c.Command))
	for _, a := range c.Command {
		v, err := r.resolve(self, false, a)
		if err != nil {
			return c, err
		}
		cmd = append(cmd, r.mask("", v))
	}
	if len(cmd) > 0 {
		c.Command = cmd
	}
	return c, nil
}

func (r *resolver) config(self string, raw json.RawMessage) (*PlannedConfig, error) {
	var c struct {
		File string         `json:"file"`
		Pass map[string]any `json:"pass"`
		Set  map[string]any `json:"set"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	pc := &PlannedConfig{From: c.File, Pass: c.Pass, Set: map[string]any{}}
	var err error
	for _, k := range sortedKeys(c.Set) {
		pc.Set[k], err = r.resolveAny(self, k, c.Set[k])
		var na *noAddressError
		if errors.As(err, &na) {
			delete(pc.Set, k) // the committed value stays: nothing runs there
			pc.Kept = append(pc.Kept, k)
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return pc, nil
}

func (r *resolver) resolveAny(self, name string, v any) (any, error) {
	switch x := v.(type) {
	case string:
		s, err := r.resolve(self, false, x)
		return r.mask(name, s), err
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			var err error
			if out[i], err = r.resolveAny(self, name, e); err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		out := map[string]any{}
		for _, k := range sortedKeys(x) {
			var err error
			if out[k], err = r.resolveAny(self, k, x[k]); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return v, nil
}

// noAddressError is a reference to a part that has no address in this
// environment: it doesn't start, or it is a stub that only sets keys.
type noAddressError struct{ Part string }

func (e *noAddressError) Error() string {
	return e.Part + " has no address here: it doesn't start, or it is a stub that only sets config keys"
}

var reEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// MissingEnvError is ${env.NAME} with NAME unset and no default.
type MissingEnvError struct{ Name string }

func (e *MissingEnvError) Error() string {
	return "the stack file uses ${env." + e.Name + "}, and " + e.Name + " isn't set"
}

// walkStrings calls fn with the path of every string inside v.
func walkStrings(path string, v any, fn func(path, s string)) {
	switch x := v.(type) {
	case string:
		fn(path, x)
	case []any:
		for i, e := range x {
			walkStrings(fmt.Sprintf("%s[%d]", path, i), e, fn)
		}
	case map[string]any:
		for _, k := range sortedKeys(x) {
			walkStrings(path+"."+k, x[k], fn)
		}
	}
}

func jsonAny(b json.RawMessage) any {
	var v any
	_ = json.Unmarshal(b, &v)
	return v
}

// depPortSpecs are the ports a generated-mode dependency lists.
func (f *File) depPortSpecs(dep string) []any {
	if d := f.Dependencies[dep]; d != nil {
		return d.Ports
	}
	return nil
}

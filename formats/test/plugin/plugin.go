// Package plugin runs a test format that lives outside this program: an
// executable on PATH named proofstack-NAME that speaks JSON on stdin and
// stdout, the way protoc plugins work. docs/plugins.md is the protocol.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Protocol is the version of the protocol this build speaks.
const Protocol = 1

// Prefix starts every plugin's file name.
const Prefix = "proofstack-"

// reName is what a format name may be.
var reName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ErrNotFound means no plugin by that name is on PATH.
var ErrNotFound = errors.New("no plugin by that name on PATH")

// Plugin is one outside test format.
type Plugin struct {
	name string
	path string
	caps plan.Caps
}

// Find looks a plugin up on PATH and asks it for its caps.
func Find(ctx context.Context, name string) (*Plugin, error) {
	if !reName.MatchString(name) {
		return nil, fmt.Errorf("%q: %w", name, ErrNotFound)
	}
	path, err := exec.LookPath(Prefix + name)
	if err != nil {
		return nil, fmt.Errorf("%s%s: %w", Prefix, name, ErrNotFound)
	}
	return Load(ctx, name, path)
}

// Load asks the plugin at path for its caps.
func Load(ctx context.Context, name, path string) (*Plugin, error) {
	p := &Plugin{name: name, path: path}
	var out struct {
		Protocol int       `json:"protocol"`
		Caps     plan.Caps `json:"caps"`
	}
	if err := p.call(ctx, "caps", nil, nil, &out); err != nil {
		return nil, err
	}
	if out.Protocol != Protocol {
		return nil, p.fail("caps", fmt.Sprintf("speaks protocol %d; this build speaks %d", out.Protocol, Protocol), nil)
	}
	p.caps = out.Caps
	return p, nil
}

// Found is a plugin seen on PATH.
type Found struct {
	Name string
	Path string
}

// List finds every proofstack-NAME executable on PATH, first one per name,
// sorted by name.
func List() []Found {
	seen := map[string]bool{}
	var out []Found
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name, ok := strings.CutPrefix(e.Name(), Prefix)
			if !ok || !reName.MatchString(name) || seen[name] {
				continue
			}
			path := filepath.Join(dir, e.Name())
			if info, err := os.Stat(path); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
				continue
			}
			seen[name] = true
			out = append(out, Found{name, path})
		}
	}
	slices.SortFunc(out, func(a, b Found) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (p *Plugin) Name() string    { return p.name }
func (p *Plugin) Path() string    { return p.path }
func (p *Plugin) Caps() plan.Caps { return p.caps }

// emitted is the answer to emit.
type emitted struct {
	Files []struct {
		Name    string `json:"name"`
		Content string `json:"content"`
		Exec    bool   `json:"exec,omitempty"`
	} `json:"files"`
	Gaps []backend.Gap `json:"gaps"`
}

// Emit sends the plan on stdin and takes back files and gaps. A plugin
// that fails gives every scenario the same gap, so nothing is dropped
// without a word.
func (p *Plugin) Emit(pl *plan.Plan) ([]backend.File, []backend.Gap) {
	var out emitted
	err := p.call(context.Background(), "emit", nil, pl, &out)
	if err == nil {
		err = checkNames(p, &out)
	}
	if err != nil {
		var gaps []backend.Gap
		for _, sc := range pl.Scenarios {
			gaps = append(gaps, backend.Gap{Scenario: sc.ID, Message: err.Error()})
		}
		return nil, gaps
	}
	files := make([]backend.File, 0, len(out.Files))
	for _, f := range out.Files {
		files = append(files, backend.File{Name: f.Name, Data: []byte(f.Content), Exec: f.Exec})
	}
	return files, out.Gaps
}

// checkNames keeps a plugin's files inside the folder they are written to.
func checkNames(p *Plugin, out *emitted) error {
	for _, f := range out.Files {
		if f.Name == "" || f.Name != filepath.Base(f.Name) || f.Name == "." || f.Name == ".." || strings.ContainsAny(f.Name, `/\`) {
			return p.fail("emit", fmt.Sprintf("file name %q is not a plain file name", f.Name), nil)
		}
	}
	return nil
}

// Read asks the plugin to parse a folder back into Plan IR.
func (p *Plugin) Read(dir string) (*plan.Plan, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var out plan.Plan
	if err := p.call(context.Background(), "parse", []string{abs}, nil, &out); err != nil {
		return nil, err
	}
	if out.Schema != plan.Schema {
		return nil, p.fail("parse", fmt.Sprintf("answered with schema %q, not %q", out.Schema, plan.Schema), nil)
	}
	return &out, nil
}

// Run asks the plugin to run a folder with vars set.
func (p *Plugin) Run(ctx context.Context, dir string, vars map[string]string) (*run.Report, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if vars == nil {
		vars = map[string]string{}
	}
	var out run.Report
	if err := p.call(ctx, "run", []string{abs}, map[string]any{"vars": vars}, &out); err != nil {
		return nil, err
	}
	if out.Schema != run.Schema {
		return nil, p.fail("run", fmt.Sprintf("answered with schema %q, not %q", out.Schema, run.Schema), nil)
	}
	if errs := run.Check(&out); len(errs) > 0 {
		return nil, p.fail("run", fmt.Sprintf("answered with Run IR that doesn't add up: %s: %s", errs[0].Path, errs[0].Message), nil)
	}
	return &out, nil
}

// Error is a plugin that failed or answered with something that isn't the
// JSON it should be.
type Error struct {
	Plugin  string `json:"plugin"`
	Command string `json:"command"`
	Message string `json:"message"`
	Stderr  string `json:"stderr,omitempty"`
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("plugin %s%s %s: %s", Prefix, e.Plugin, e.Command, e.Message)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (p *Plugin) fail(cmd, msg string, stderr []byte) error {
	return &Error{Plugin: p.name, Command: cmd, Message: msg, Stderr: lastLines(string(stderr), 5)}
}

// call runs one subcommand. Exit 3 means a tool the plugin needs is
// missing; any other exit but 0 is a failure.
func (p *Plugin) call(ctx context.Context, cmd string, args []string, in, out any) error {
	c := exec.CommandContext(ctx, p.path, append([]string{cmd}, args...)...)
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		c.Stdin = bytes.NewReader(b)
	}
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	if err := c.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 3 {
			return backend.MissingTool(p.fail(cmd, "a tool it needs is missing", stderr.Bytes()).Error())
		}
		return p.fail(cmd, err.Error(), stderr.Bytes())
	}
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return p.fail(cmd, "answered with invalid JSON: "+err.Error(), stderr.Bytes())
	}
	if dec.More() {
		return p.fail(cmd, "answered with more than one JSON document", stderr.Bytes())
	}
	return nil
}

// lastLines keeps the end of a plugin's stderr, where the reason usually is.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

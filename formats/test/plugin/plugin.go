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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Protocol is the version of the protocol this build speaks.
const Protocol = 1

// Prefix starts every plugin's file name.
const Prefix = "proofstack-"

// FormatFile is the file emit writes beside a plugin's files, holding the
// format's name, so later commands know which plugin reads and runs the
// folder. A plugin may not write a file by this name itself.
const FormatFile = ".proofstack-format"

// capsTimeout bounds the caps call, so one stuck plugin on PATH can't hang
// proofstack formats.
const capsTimeout = 10 * time.Second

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
	ctx, cancel := context.WithTimeout(ctx, capsTimeout)
	defer cancel()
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
// sorted by name. Relative PATH entries such as "." are skipped, as
// exec.LookPath does, so a plugin in the current folder never runs.
func List() []Found {
	seen := map[string]bool{}
	var out []Found
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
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
// without a word; EmitPlan returns the failure instead.
func (p *Plugin) Emit(pl *plan.Plan) ([]backend.File, []backend.Gap) {
	files, gaps, err := p.EmitPlan(pl)
	if err != nil {
		gaps = nil
		for _, sc := range pl.Scenarios {
			gaps = append(gaps, backend.Gap{Scenario: sc.ID, Message: err.Error()})
		}
	}
	return files, gaps
}

// EmitPlan is Emit with the plugin's failure, such as a missing tool, kept
// as an error.
func (p *Plugin) EmitPlan(pl *plan.Plan) ([]backend.File, []backend.Gap, error) {
	var out emitted
	if err := p.call(context.Background(), "emit", nil, pl, &out); err != nil {
		return nil, nil, err
	}
	files := make([]backend.File, 0, len(out.Files))
	for _, f := range out.Files {
		if !plainName(f.Name) {
			return nil, nil, p.fail("emit", fmt.Sprintf("file name %q is not a plain file name", f.Name), nil)
		}
		files = append(files, backend.File{Name: f.Name, Data: []byte(f.Content), Exec: f.Exec})
	}
	return files, out.Gaps, nil
}

// plainName keeps a plugin's files inside the folder they are written to,
// and off the name Proofstack keeps for itself.
func plainName(n string) bool {
	return filepath.IsLocal(n) && n == filepath.Base(n) && !strings.Contains(n, `\`) && n != FormatFile
}

// Read asks the plugin to parse a folder back into Plan IR.
func (p *Plugin) Read(dir string) (*plan.Plan, error) {
	var out plan.Plan
	if err := p.callDir(context.Background(), "parse", dir, nil, &out, &out.Schema, plan.Schema); err != nil {
		return nil, err
	}
	return &out, nil
}

// Run asks the plugin to run a folder with vars set.
func (p *Plugin) Run(ctx context.Context, dir string, vars map[string]string) (*run.Report, error) {
	if vars == nil {
		vars = map[string]string{}
	}
	var out run.Report
	if err := p.callDir(ctx, "run", dir, map[string]any{"vars": vars}, &out, &out.Schema, run.Schema); err != nil {
		return nil, err
	}
	if errs := run.Check(&out); len(errs) > 0 {
		return nil, p.fail("run", fmt.Sprintf("answered with Run IR that doesn't add up: %s: %s", errs[0].Path, errs[0].Message), nil)
	}
	return &out, nil
}

// callDir runs a subcommand on a folder and checks the schema it answered with.
func (p *Plugin) callDir(ctx context.Context, cmd, dir string, in, out any, schema *string, want string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := p.call(ctx, cmd, []string{abs}, in, out); err != nil {
		return err
	}
	if *schema != want {
		return p.fail(cmd, fmt.Sprintf("answered with schema %q, not %q", *schema, want), nil)
	}
	return nil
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
	// A stopped plugin gets a moment to close what it started.
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 5 * time.Second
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
	if err := dec.Decode(&struct{}{}); err != io.EOF {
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

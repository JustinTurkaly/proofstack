package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// sessionStartEnv turns the session start hook off (off, 0, false, no) or
// down to the doctor's checks (doctor).
const sessionStartEnv = "ENVSTACK_SESSION_START"

// hookMarker is how a settings file or the plugin's script spots the hook.
const hookMarker = "envstack hook session-start"

// hookCommand is the SessionStart command envstack init and envstack hook
// install put in .claude/settings.json. It never fails the session: with no
// envstack on PATH it says how to install it, and it always exits 0.
const hookCommand = `cd "${CLAUDE_PROJECT_DIR:-.}" && if command -v envstack >/dev/null 2>&1; then ` + hookMarker + ` 2>/dev/null; else echo "envstack isn't installed, so the stack wasn't started. Install it: go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest"; fi; exit 0`

// hookTimeout is the seconds Claude Code gives the hook; session-start's
// own --wait stays under it.
const hookTimeout = 300

// Session states session-start reports.
const (
	sessionSkipped    = "skipped"     // turned off with ENVSTACK_SESSION_START
	sessionNoStack    = "no_stack"    // no stack file here
	sessionChecked    = "checked"     // ENVSTACK_SESSION_START=doctor: checks only
	sessionKept       = "kept"        // already up and healthy
	sessionStarted    = "started"     // started now and healthy
	sessionNotStarted = "not_started" // couldn't start; why says why
)

type sessionDoc struct {
	State    string     `json:"state"`
	Why      string     `json:"why"`
	Stack    string     `json:"stack,omitempty"`
	Instance string     `json:"instance,omitempty"`
	Doctor   *doctorDoc `json:"doctor,omitempty"`
	// Problems are the doctor's failed checks, each with its fix.
	Problems []string `json:"problems"`
	VarsFile string   `json:"vars_file,omitempty"`
	Vars     []string `json:"vars,omitempty"`
	Next     []string `json:"next"`
}

// Seams the tests replace: the machine the doctor reads and the start.
var (
	sessionMachine = realMachine
	sessionStartFn = func(a *app, f *stackfile.File, name string, wait time.Duration, env *stackfile.Environment, auto bool, driver string) error {
		return a.startStack(f, name, wait, env, auto, driver)
	}
)

func (a *app) hook(args []string) error {
	if len(args) == 0 {
		return badInput("run envstack hook session-start, or envstack hook install", "hook needs session-start or install")
	}
	switch args[0] {
	case "session-start":
		return a.sessionStart(args[1:])
	case "install":
		return a.hookInstall(args[1:])
	}
	return badInput("run envstack hook session-start, or envstack hook install", "hook has no %q", args[0])
}

// sessionStart gets a coding session's stack ready: the doctor's checks,
// then the instance kept when it's up and healthy, else started with a
// bounded wait, then a short summary. It always exits 0 once its flags
// parse, so a session never fails because of it.
func (a *app) sessionStart(args []string) error {
	fs := newFlags("hook session-start")
	file := fs.String("file", defaultFile(), "the stack file")
	instName := fs.String("instance", defaultInstance(), "the instance name, or auto to name it after the git worktree")
	wait := fs.Duration("wait", 2*time.Minute, "how long starting may take before the hook gives up and says so")
	driver := fs.String("driver", driverAuto, "docker, native or auto, as for envstack up")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("hook session-start takes flags only", "hook session-start doesn't take %q", pos[0])
	}
	if *driver != driverDocker && *driver != driverNative && *driver != driverAuto {
		return badInput("use --driver docker, native or auto", "--driver %q isn't docker, native or auto", *driver)
	}
	if *wait <= 0 {
		return badInput("use a positive duration, like --wait 2m", "--wait %s isn't a usable time", *wait)
	}
	doc := a.runSessionStart(*file, *instName, *wait, *driver)
	return a.result(doc, func(w io.Writer) { printSession(w, doc) })
}

func (a *app) runSessionStart(file, instName string, wait time.Duration, driver string) *sessionDoc {
	doc := &sessionDoc{Problems: []string{}, Next: []string{}}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv(sessionStartEnv)))
	switch mode {
	case "off", "0", "false", "no":
		doc.State, doc.Why = sessionSkipped, sessionStartEnv+"="+mode
		return doc
	}
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		doc.State, doc.Why = sessionNoStack, "no "+file+" here"
		doc.Next = append(doc.Next, "envstack init drafts one from the repo")
		return doc
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d := runDoctor(ctx, sessionMachine(), file, true)
	doc.Doctor, doc.Stack = d, d.Stack
	blocked := ""
	for _, c := range d.Checks {
		if c.Status != checkFail {
			continue
		}
		p := c.Name + ": " + c.Detail
		if c.Fix != "" {
			p += ". Fix: " + c.Fix
		}
		doc.Problems = append(doc.Problems, p)
		if c.ID == "stack-file" || c.ID == "env" {
			blocked = c.Name + " failed the doctor's check"
		}
	}
	if mode == "doctor" {
		doc.State, doc.Why = sessionChecked, sessionStartEnv+"=doctor, so nothing was started"
		doc.Next = append(doc.Next, "envstack up starts the stack")
		return doc
	}
	if blocked != "" {
		doc.State, doc.Why = sessionNotStarted, blocked
		doc.Next = append(doc.Next, "fix the problems below, then run envstack up")
		return doc
	}

	f, err := stackfile.Load(file)
	if err != nil {
		doc.State, doc.Why = sessionNotStarted, asCLIError(err).Message
		return doc
	}
	name, err := instanceName(instName, file)
	if err != nil {
		doc.State, doc.Why = sessionNotStarted, asCLIError(err).Message
		return doc
	}
	doc.Instance = name
	inst := instance.New(f.Dir, name)
	common := []string{"--file", file, "--instance", name}

	st, _ := inst.LoadState()
	if st != nil {
		if _, err := a.sub("health", common); err == nil {
			doc.State, doc.Why = sessionKept, "already up and healthy"
		}
	}
	if doc.State == "" {
		began := time.Now()
		auto := st != nil && st.AutoPorts
		a.progress("starting %s for this session", name)
		rep, err := a.subRun(func(s *app) error { return sessionStartFn(s, f, name, wait, f.Everything(), auto, driver) })
		if err != nil {
			e := asCLIError(err)
			doc.State, doc.Why = sessionNotStarted, e.Message
			if bad := failing(rep.Report); len(bad) > 0 {
				doc.Why = "not healthy: " + strings.Join(bad, ", ")
			} else if doc.Why == "" {
				doc.Why = "envstack up stopped"
			}
			if e.Fix != "" {
				doc.Why += ". Fix: " + e.Fix
			}
			doc.Next = append(doc.Next, "envstack health --instance "+name+" shows what failed", "envstack up --driver native runs it without Docker when every dependency has a native: block")
			return doc
		}
		doc.State, doc.Why = sessionStarted, fmt.Sprintf("started in %s", time.Since(began).Round(time.Second))
	}
	if vars, err := a.sub("env", append([]string{"--format", "json"}, common...)); err == nil {
		doc.Vars = keysOf(vars.Vars)
	}
	doc.VarsFile = inst.Rel("vars.env")
	doc.Next = append(doc.Next, "envstack status", "envstack exec -- <command> runs it with the stack's vars")
	return doc
}

func printSession(w io.Writer, doc *sessionDoc) {
	stack := doc.Stack
	if stack == "" {
		stack = "the stack"
	}
	switch doc.State {
	case sessionSkipped:
		fmt.Fprintf(w, "envstack: session start hook is off (%s).\n", doc.Why)
		return
	case sessionNoStack:
		fmt.Fprintf(w, "envstack: %s, so nothing to start. %s.\n", doc.Why, doc.Next[0])
		return
	case sessionKept, sessionStarted:
		verb := "kept"
		if doc.State == sessionStarted {
			verb = "started"
		}
		fmt.Fprintf(w, "envstack: %s is ready (%s instance %s, %s).\n", stack, verb, doc.Instance, doc.Why)
	case sessionChecked:
		fmt.Fprintf(w, "envstack: checked %s (%s).\n", stack, doc.Why)
	default:
		fmt.Fprintf(w, "envstack: %s isn't running: %s.\n", stack, doc.Why)
	}
	if d := doc.Doctor; d != nil {
		var warned []string
		for _, c := range d.Checks {
			if c.Status == checkWarn {
				warned = append(warned, c.Name)
			}
		}
		line := fmt.Sprintf("  doctor: %d passed, %d warnings, %d failed", d.Passed, d.Warnings, d.Failed)
		if len(warned) > 0 {
			line += " (warnings: " + strings.Join(warned, ", ") + ")"
		}
		fmt.Fprintln(w, line)
	}
	for _, p := range doc.Problems {
		fmt.Fprintf(w, "  - %s\n", p)
	}
	if doc.VarsFile != "" {
		names := strings.Join(doc.Vars, ", ")
		if names == "" {
			names = "none yet"
		}
		fmt.Fprintf(w, "  vars: %s (%s)\n", doc.VarsFile, names)
	}
	if len(doc.Next) > 0 {
		fmt.Fprintf(w, "  next: %s\n", strings.Join(doc.Next, "; "))
	}
}

type hookInstallDoc struct {
	Settings string `json:"settings"`
	// Added is false when the hook was already there.
	Added   bool   `json:"added"`
	Command string `json:"command"`
	DryRun  bool   `json:"dry_run"`
}

// hookInstall runs envstack hook install [--dir D] [--dry-run]: add the
// session start hook to the repo's .claude/settings.json.
func (a *app) hookInstall(args []string) error {
	fs := newFlags("hook install")
	dir := fs.String("dir", ".", "the repo to add the hook to")
	dry := fs.Bool("dry-run", false, "say what would change, write nothing")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("hook install takes flags only", "hook install doesn't take %q", pos[0])
	}
	doc, err := installHook(*dir, *dry)
	if err != nil {
		return err
	}
	return a.result(doc, func(w io.Writer) { printHookInstall(w, doc) })
}

func printHookInstall(w io.Writer, doc *hookInstallDoc) {
	switch {
	case !doc.Added:
		fmt.Fprintf(w, "The session start hook is already in %s.\n", doc.Settings)
	case doc.DryRun:
		fmt.Fprintf(w, "Would add the session start hook to %s (dry run, nothing written).\n", doc.Settings)
	default:
		fmt.Fprintf(w, "Added the session start hook to %s. Turn it off for one session with %s=off.\n", doc.Settings, sessionStartEnv)
	}
}

// installHook adds a SessionStart entry that runs envstack hook
// session-start to dir/.claude/settings.json, keeping everything else in
// the file. It changes nothing when the hook is already there.
func installHook(dir string, dry bool) (*hookInstallDoc, error) {
	path := filepath.Join(dir, ".claude", "settings.json")
	doc := &hookInstallDoc{Settings: path, Command: hookCommand, DryRun: dry}
	settings := map[string]any{}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if strings.Contains(string(raw), hookMarker) {
			return doc, nil
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &settings); err != nil {
				return nil, badInput("fix the JSON in "+path+", then run envstack hook install", "%s isn't valid JSON: %v", path, err)
			}
		}
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		if _, ok := settings["hooks"]; ok {
			return nil, badInput("make hooks an object in "+path, "%s has a hooks key that isn't an object", path)
		}
		hooks = map[string]any{}
	}
	starts, _ := hooks["SessionStart"].([]any)
	starts = append(starts, map[string]any{
		"matcher": "startup|resume",
		"hooks": []any{map[string]any{
			"type":    "command",
			"command": hookCommand,
			"timeout": hookTimeout,
		}},
	})
	hooks["SessionStart"] = starts
	settings["hooks"] = hooks
	doc.Added = true
	if dry {
		return doc, nil
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return doc, os.WriteFile(path, append(out, '\n'), 0o644)
}

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/tools"
)

// readVars reads the outputs up wrote for a healthy instance. A missing
// file means the instance isn't up, or its last up failed.
func (t *target) readVars(name string) (map[string]string, error) {
	f, err := os.Open(t.inst.Path("vars.env"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, notUp(name)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vars := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			vars[k] = v
		}
	}
	return vars, sc.Err()
}

func notUp(name string) *cliError {
	return &cliError{Code: exitUnhealthy,
		Message: fmt.Sprintf("instance %s isn't up and healthy, so it has no outputs", name),
		Fix:     "run envstack up --instance " + name + " and check that it reports healthy"}
}

func sortedVarKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type envDoc struct {
	Instance string            `json:"instance"`
	File     string            `json:"file"`
	Vars     map[string]string `json:"vars"`
}

func (a *app) env(args []string) error {
	fs := newFlags("env")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	name := fs.String("instance", "main", "the instance")
	format := fs.String("format", "dotenv", "dotenv, json or shell")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("env takes flags only; run envstack env -h", "env doesn't take %q", pos[0])
	}
	if *format != "dotenv" && *format != "json" && *format != "shell" {
		return badInput("use --format dotenv, json or shell", "unknown format %q", *format)
	}
	if a.json && *format != "dotenv" && *format != "json" {
		return badInput("leave out --json to get --format "+*format, "--json prints a JSON document, not %s", *format)
	}
	t, err := a.target(*file, *name, false)
	if err != nil {
		return err
	}
	vars, err := t.readVars(*name)
	if err != nil {
		return err
	}
	if a.json {
		return a.writeJSON(&envDoc{Instance: *name, File: t.inst.Rel("vars.env"), Vars: vars})
	}
	if *format == "json" {
		return a.writeJSON(vars)
	}
	for _, k := range sortedVarKeys(vars) {
		if *format == "shell" {
			fmt.Fprintf(a.out, "export %s=%s\n", envName(k), shellQuote(vars[k]))
		} else {
			fmt.Fprintf(a.out, "%s=%s\n", k, vars[k])
		}
	}
	return nil
}

// envName makes an output name usable as a shell variable.
func envName(k string) string { return strings.ReplaceAll(k, "-", "_") }

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

type toolsDoc struct {
	Cache string        `json:"cache"`
	Tools []*tools.Tool `json:"tools"`
}

// ensureTools makes the stack file's pinned tools ready and says on
// stderr which ones it fetched and which other versions it passed over.
func (a *app) ensureTools(f *stackfile.File) (*toolsDoc, error) {
	cache, err := tools.DefaultCache()
	if err != nil {
		return nil, err
	}
	doc := &toolsDoc{Cache: cache, Tools: []*tools.Tool{}}
	if f == nil || len(f.Tools) == 0 {
		return doc, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	fetcher := &tools.Fetcher{Cache: cache}
	got, err := fetcher.Ensure(ctx, f.Tools)
	var te *tools.Error
	if errors.As(err, &te) {
		return nil, &cliError{Code: exitToolMissing, Message: te.Error(), Fix: te.Fix}
	}
	if err != nil {
		return nil, err
	}
	for _, t := range got {
		if t.Fetched {
			a.progress("fetched %s %s into %s", t.Name, t.Version, t.Dir)
		}
		if t.OnPath != nil {
			a.progress("using pinned %s %s, not %s %s at %s", t.Name, t.Version, t.Name, t.OnPath.Version, t.OnPath.Path)
		}
	}
	doc.Tools = got
	return doc, nil
}

func (a *app) tools(args []string) error {
	fs := newFlags("tools")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("tools takes flags only; run envstack tools -h", "tools doesn't take %q", pos[0])
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	doc, err := a.ensureTools(f)
	if err != nil {
		return err
	}
	return a.result(doc, func(w io.Writer) {
		if len(doc.Tools) == 0 {
			fmt.Fprintln(w, "The stack file pins no tools.")
			return
		}
		for _, t := range doc.Tools {
			fmt.Fprintf(w, "%-10s %-10s %s\n", t.Name, t.Version, t.Bin)
		}
	})
}

// exec runs a command with the instance's outputs in its environment and
// the pinned tools first on its PATH. Its exit code is the command's.
func (a *app) exec(args []string) error {
	ours, cmd := args, []string(nil)
	for i, s := range args {
		if s == "--" {
			ours, cmd = args[:i], args[i+1:]
			break
		}
	}
	fs := newFlags("exec")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	name := fs.String("instance", "main", "the instance")
	pos, err := a.flags(fs, ours)
	if err != nil {
		return err
	}
	if cmd == nil {
		cmd = pos
	} else if len(pos) > 0 {
		return badInput("put the command after --: envstack exec -- CMD", "exec doesn't take %q before --", pos[0])
	}
	if len(cmd) == 0 {
		return badInput("envstack exec -- proofstack run tests/e2e/TICKET", "no command to run")
	}
	t, err := a.target(*file, *name, false)
	if err != nil {
		return err
	}
	if t.state == nil {
		return notUp(*name)
	}
	if deps, svcs, all := t.check(); !all {
		var down []string
		for _, p := range append(deps, svcs...) {
			if p.State != health.Healthy && p.State != health.Running && p.State != health.Completed {
				down = append(down, p.Name+" is "+p.State)
			}
		}
		return &cliError{Code: exitUnhealthy,
			Message: fmt.Sprintf("instance %s isn't healthy: %s", *name, strings.Join(down, ", ")),
			Fix:     "run envstack up --instance " + *name + " to start what stopped, then run exec again"}
	}
	vars, err := t.readVars(*name)
	if err != nil {
		return err
	}
	td, err := a.ensureTools(t.f)
	if err != nil {
		return err
	}
	env := os.Environ()
	var dirs []string
	for _, t := range td.Tools {
		dirs = append(dirs, t.Dir)
	}
	if p := os.Getenv("PATH"); p != "" {
		dirs = append(dirs, p)
	}
	path := strings.Join(dirs, string(os.PathListSeparator))
	env = append(env, "PATH="+path, "ENVSTACK_INSTANCE="+*name, "ENVSTACK_VARS="+t.inst.Path("vars.env"))
	for _, k := range sortedVarKeys(vars) {
		env = append(env, "PROOFSTACK_VAR_"+k+"="+vars[k])
	}
	bin, err := lookPath(cmd[0], path)
	if err != nil {
		return &cliError{Code: exitToolMissing, Message: fmt.Sprintf("%s isn't on PATH", cmd[0]),
			Fix: "install it, pin it under tools in the stack file, or give its full path"}
	}
	c := exec.Command(bin, cmd[1:]...)
	c.Env, c.Stdin, c.Stdout, c.Stderr = env, os.Stdin, a.out, a.log
	if err := c.Start(); err != nil {
		return &cliError{Code: exitToolMissing, Message: "couldn't run " + cmd[0] + ": " + err.Error(),
			Fix: "check that it's a program this machine can run"}
	}
	// Pass Ctrl-C and a CI job's stop on to the command, so it isn't
	// left running against the stack.
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case sig := <-sigs:
				_ = c.Process.Signal(sig)
			case <-done:
				return
			}
		}
	}()
	err = c.Wait()
	signal.Stop(sigs)
	close(done)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code := ee.ExitCode()
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal()) // as a shell reports it
		}
		if code < 0 {
			code = 128
		}
		return &cliError{Code: code, shown: true}
	}
	if err != nil {
		return &cliError{Code: exitToolMissing, Message: "couldn't run " + cmd[0] + ": " + err.Error(),
			Fix: "check that it's a program this machine can run"}
	}
	return nil
}

// lookPath finds a command on the PATH exec will give it, so a pinned
// tool is found first.
func lookPath(name, path string) (string, error) {
	if strings.ContainsRune(name, os.PathSeparator) {
		return name, nil
	}
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue // never the current folder, as exec.LookPath
		}
		c := filepath.Join(d, name)
		if st, err := os.Stat(c); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return c, nil
		}
	}
	return "", exec.ErrNotFound
}

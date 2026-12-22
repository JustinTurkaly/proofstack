package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/JustinTurkaly/proofstack/core/mutate"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// mutateCmd is mutation testing (HONEY-240): it makes small deliberate
// changes to the code a requirement covers, runs the test folder after
// each one, and marks a requirement weakly proven when none of its linked
// tests fails on any change.
func (a *app) mutateCmd(args []string) error {
	fs := newFlags("mutate")
	var srcs stringList
	fs.Var(&srcs, "src", "a source file to change, as FILE or REQ-1,REQ-2=FILE; give it once for each file")
	max := fs.Int("max", 40, "most changes to try in each file, spread through it")
	timeout := fs.Duration("timeout", 0, "longest one run of the tests may take before its change counts as caught (default 5 times the first run, at least 30s)")
	vars := fs.String("vars", "", "variables file (default: vars.env in the folder)")
	out := fs.String("o", "", "file to save the result to (default DIR/.proofstack/mutation.json)")
	mdPath := fs.String("markdown", "", "also write the PR comment to this file")
	failWeak := fs.Bool("fail-weak", false, "exit 1 when a requirement is only weakly proven")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	if len(srcs) == 0 {
		return badInput("name the code the tests cover with --src FILE, or --src REQ-1=FILE for one requirement's code", "no source file given")
	}
	if *max <= 0 {
		return badInput("give --max a whole number above 0", "--max is %d", *max)
	}
	p, err := readTestPlan(dir, "")
	if err != nil {
		return err
	}
	for _, sc := range p.Scenarios {
		if len(sc.Steps) > 0 && sc.Steps[0].Kind == plan.KindApp {
			return badInput("mutate a plan whose tests run here", "%s has app steps, whose saved results can't change with the code", dir)
		}
	}
	all := planReqs(p)
	if len(all) == 0 {
		return badInput("add covers to the plan's scenarios, so each test is linked to the requirements it proves", "no scenario in %s covers a requirement", dir)
	}
	type target struct {
		file string
		reqs []string
	}
	var targets []target
	linked := map[string]bool{}
	for _, s := range srcs {
		t := target{file: s, reqs: all}
		if m := srcReqsRe.FindStringSubmatch(s); m != nil {
			ids, file := m[1], m[2]
			t.file, t.reqs = file, nil
			for _, id := range strings.Split(ids, ",") {
				id = strings.TrimSpace(id)
				if !contains(all, id) {
					return badInput("name a requirement one of the plan's scenarios covers ("+strings.Join(all, ", ")+")", "no test covers %s", id)
				}
				t.reqs = append(t.reqs, id)
			}
		}
		if _, err := os.Stat(t.file); err != nil {
			return badInput("give a source file that exists", "%v", err)
		}
		for _, id := range t.reqs {
			linked[id] = true
		}
		targets = append(targets, t)
	}

	// Each change is made in place and undone before the next. A copy is
	// kept beside the run in case this process is killed in between, so a
	// run that was stopped is put right before anything else.
	backups := filepath.Join(dir, ".proofstack", "mutate-backup")
	if entries, _ := os.ReadDir(backups); len(entries) > 0 {
		return badInput("an earlier mutation run was stopped; copy the files in "+backups+" back over the source files, then delete that folder", "%s has files from an unfinished run", backups)
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "proofstack-mutate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	// Ctrl-C or a stop only cancels: the loop below stops the tests, puts
	// the file back and cleans up before it exits.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	var stopped os.Signal
	stopSeen := make(chan struct{})
	go func() {
		select {
		case sig := <-sigs:
			stopped = sig
			close(stopSeen)
			cancel()
		case <-ctx.Done():
		}
	}()
	stoppedErr := func(what string) error {
		<-stopSeen
		code := 130
		if stopped == syscall.SIGTERM {
			code = 143
		}
		return &cliError{Code: code, Message: "mutation testing was stopped; " + what}
	}

	runTests := func(limit time.Duration) (*run.Report, bool, error) {
		rctx, rcancel := context.WithTimeout(ctx, limit)
		defer rcancel()
		rf := filepath.Join(tmp, "run.json")
		os.Remove(rf)
		cmdArgs := []string{"--json", "run", "-o", rf}
		if *vars != "" {
			cmdArgs = append(cmdArgs, "--vars", *vars)
		}
		cmd := exec.CommandContext(rctx, exe, append(cmdArgs, dir)...)
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
		// No bytecode caches beside the code: a stale one could hide a change.
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		killGroup(cmd)
		cmd.WaitDelay = 5 * time.Second
		err := cmd.Run()
		if rctx.Err() != nil {
			return nil, true, nil
		}
		var r run.Report
		if rerr := readJSONFile(rf, run.Schema, &r); rerr != nil {
			if err == nil {
				err = rerr
			}
			return nil, false, err
		}
		return &r, false, nil
	}

	// The tests have to pass on the code as it is, or a failure says nothing.
	start := time.Now()
	base, timedOut, err := runTests(30 * time.Minute)
	switch {
	case ctx.Err() != nil:
		return stoppedErr("no file was changed")
	case timedOut:
		return &cliError{Code: 2, Message: fmt.Sprintf("the tests in %s didn't finish in 30 minutes", dir), Fix: "run proofstack run " + dir + " and make it finish first"}
	case err != nil || base == nil:
		return &cliError{Code: 2, Message: fmt.Sprintf("the tests in %s could not run: %v", dir, err), Fix: "run proofstack run " + dir + " and fix what it says first"}
	case base.Status != run.Passed:
		return &cliError{Code: 2, Message: fmt.Sprintf("the tests in %s don't pass on the code as it is", dir), Fix: "fix the failing tests first: a change can only be caught by tests that pass without it"}
	}
	if *timeout <= 0 {
		*timeout = 5 * time.Since(start)
		if *timeout < 30*time.Second {
			*timeout = 30 * time.Second
		}
	}

	if err := os.MkdirAll(backups, 0o755); err != nil {
		return err
	}
	keepBackups := false
	defer func() {
		if !keepBackups {
			os.RemoveAll(backups)
		}
	}()

	res := &mutate.Result{Schema: mutate.Schema}
	n := 0
	// Every write gets a newer modification time, a second apart, so a
	// tool that caches by time and size (Python's bytecode, make) never
	// takes a changed file, or the restored one, for the one it saw.
	stamp := time.Now()
	write := func(path string, b []byte, mode os.FileMode) error {
		if err := os.WriteFile(path, b, mode); err != nil {
			return err
		}
		stamp = stamp.Add(time.Second)
		return os.Chtimes(path, stamp, stamp)
	}
	for i, t := range targets {
		src, err := os.ReadFile(t.file)
		if err != nil {
			return err
		}
		info, err := os.Stat(t.file)
		if err != nil {
			return err
		}
		res.Files = append(res.Files, t.file)
		changes := mutate.Changes(t.file, src)
		if len(changes) == 0 {
			res.Unknown = append(res.Unknown, "no change could be made to "+t.file)
			continue
		}
		picked := mutate.Sample(changes, *max)
		if len(picked) < len(changes) {
			res.Unknown = append(res.Unknown, fmt.Sprintf("%d of the %d possible changes to %s (raise --max to try more)", len(changes)-len(picked), len(changes), t.file))
		}
		backup := filepath.Join(backups, fmt.Sprintf("%d-%s", i, filepath.Base(t.file)))
		if err := os.WriteFile(backup, src, 0o644); err != nil {
			return err
		}
		restore := func() error {
			if err := write(t.file, src, info.Mode().Perm()); err != nil {
				keepBackups = true
				return &cliError{Code: 2, Message: fmt.Sprintf("couldn't put %s back as it was: %v", t.file, err), Fix: "copy " + backup + " over " + t.file}
			}
			return nil
		}
		for _, c := range picked {
			if ctx.Err() != nil {
				return stoppedErr(t.file + " is as it was")
			}
			n++
			m := mutate.Mutant{ID: fmt.Sprintf("M%d", n), File: t.file, Line: c.Line, From: c.From, To: c.To, Requirements: t.reqs}
			if a.log != nil && !a.json {
				fmt.Fprintf(a.log, "proofstack: trying %s\n", m.Describe())
			}
			if err := write(t.file, c.Apply(src), info.Mode().Perm()); err != nil {
				if rerr := restore(); rerr != nil {
					return rerr
				}
				return err
			}
			r, timedOut, rerr := runTests(*timeout)
			if err := restore(); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return stoppedErr(t.file + " is back as it was")
			}
			switch {
			case timedOut:
				m.Killed, m.TimedOut = true, true
			case rerr != nil || r == nil:
				m.Killed, m.Broke = true, true
			default:
				m.KilledBy = failedSteps(r)
				m.Killed = len(m.KilledBy) > 0 || r.Status != run.Passed
			}
			res.Mutants = append(res.Mutants, m)
		}
		os.Remove(backup)
	}
	var ids []string
	for id := range linked {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	res.Score(ids, stepCovers(p, base))

	if *out == "" {
		*out = filepath.Join(dir, ".proofstack", "mutation.json")
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if *mdPath != "" {
		if err := os.WriteFile(*mdPath, []byte(mutate.Markdown(res)), 0o644); err != nil {
			return err
		}
	}
	err = a.result(map[string]any{"mutation": res, "file": *out}, func(w io.Writer) {
		fmt.Fprintf(w, "Tried %d changes in %s.\n", len(res.Mutants), strings.Join(res.Files, ", "))
		for _, q := range res.Requirements {
			fmt.Fprintf(w, "  %s  %s: caught %d of %d\n", q.ID, q.Strength, q.Killed, q.Mutants)
			for _, id := range q.Survived {
				if m := res.Mutant(id); m != nil {
					fmt.Fprintf(w, "      not caught: %s\n", m.Describe())
				}
			}
		}
		for _, u := range res.Unknown {
			fmt.Fprintf(w, "Not tried: %s\n", u)
		}
		fmt.Fprintf(w, "Saved to %s\n", *out)
	})
	if err != nil {
		return err
	}
	if *failWeak && res.Status == mutate.Weak {
		return done(1)
	}
	return nil
}

// planReqs lists every requirement a scenario or step covers.
func planReqs(p *plan.Plan) []string {
	seen := map[string]bool{}
	var out []string
	add := func(ids []string) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	for _, sc := range p.Scenarios {
		add(sc.Covers)
		for _, st := range sc.Steps {
			add(st.Covers)
		}
	}
	sort.Strings(out)
	return out
}

// stepCovers maps each step of a run to the requirements its test covers:
// its scenario's and its own. A scenario's id maps to the scenario's, for
// a scenario that failed with no failed step.
func stepCovers(p *plan.Plan, r *run.Report) map[string][]string {
	scen := map[string][]string{}
	step := map[string][]string{}
	for _, sc := range p.Scenarios {
		scen[sc.ID] = sc.Covers
		for _, st := range sc.Steps {
			if len(st.Covers) > 0 {
				step[st.ID] = st.Covers
			}
		}
	}
	out := map[string][]string{}
	for _, sc := range r.Scenarios {
		out[sc.ID] = scen[sc.ID]
		for _, st := range sc.Steps {
			out[st.ID] = append(append([]string{}, scen[sc.ID]...), step[st.ID]...)
		}
	}
	return out
}

// failedSteps lists the steps that failed, and a failed scenario's id
// when none of its steps did.
func failedSteps(r *run.Report) []string {
	var out []string
	for _, sc := range r.Scenarios {
		n := len(out)
		for _, st := range sc.Steps {
			if st.Status == run.Failed || st.Status == run.Errored {
				out = append(out, st.ID)
			}
		}
		if len(out) == n && (sc.Status == run.Failed || sc.Status == run.Errored) {
			out = append(out, sc.ID)
		}
	}
	return out
}

// srcReqsRe reads --src REQ-1,REQ-2=FILE; a FILE with no requirement ids
// in front keeps any = in its name.
var srcReqsRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.]*-\d+(?:\s*,\s*[A-Za-z][A-Za-z0-9_.]*-\d+)*)=(.+)$`)

// readMutationFlag reads run's and evidence's --mutation file, if any.
func readMutationFlag(path string) (*mutate.Result, error) {
	if path == "" {
		return nil, nil
	}
	var m mutate.Result
	if err := readJSONFile(path, mutate.Schema, &m); err != nil {
		var ce *cliError
		if errors.As(err, &ce) {
			return nil, err
		}
		return nil, badInput("give a file from proofstack mutate", "%v", err)
	}
	return &m, nil
}

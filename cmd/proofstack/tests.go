package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/record"
	"github.com/JustinTurkaly/proofstack/core/render"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/style"
	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
	"github.com/JustinTurkaly/proofstack/formats/test/junit"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
)

func (a *app) emit(args []string) error {
	fs := newFlags("emit")
	to := fs.String("to", "hurl", "test format to write")
	out := fs.String("o", ".", "folder to write the files to")
	sourceOnly := fs.Bool("source-only", false, "with --to curl: write the plan as "+curl.SourceFile+" in place of the scripts, which are then made at each run")
	files, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	be, err := testFormat(*to)
	if err != nil {
		return err
	}
	if *sourceOnly && be.Name() != "curl" {
		return badInput("add --to curl, or leave --source-only out", "--source-only is for curl scripts; %s files are the source themselves", be.Name())
	}
	if !*sourceOnly && curl.IsSourceOnly(*out) {
		return badInput("add --to curl --source-only, or delete "+filepath.Join(*out, curl.SourceFile)+" to save test files there", "%s keeps its plan in place of its test files", *out)
	}
	if len(files) != 1 {
		return badInput("give one Plan IR file, such as the output of proofstack read", "give exactly one Plan IR file")
	}
	if st, err := os.Stat(files[0]); *sourceOnly && err == nil && st.IsDir() {
		return a.toSource(files[0], *out)
	}
	if _, err := curl.Scripts(*out); *sourceOnly && err == nil {
		return fmt.Errorf("%s %w", *out, curl.ErrSavedScripts)
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		return err
	}
	if errs, err := core.Validate(b); err != nil || len(errs) > 0 {
		if err != nil {
			return badInput("give a Plan IR file; proofstack schema plan prints its shape", "%s: %v", files[0], err)
		}
		e := errs[0]
		return badInput(e.Fix, "%s is not valid Plan IR (%s): %s: %s", files[0], plural(len(errs), "problem"), e.Path, e.Message)
	}
	var raw plan.Plan
	if err := readJSONFile(files[0], plan.Schema, &raw); err != nil {
		return err
	}
	// Setup blocks are written out into each scenario that uses them, so
	// the files run with the back end alone.
	pp, err := plan.Expand(&raw)
	if err != nil {
		return badInput("fix the plan's setup blocks; proofstack lint "+files[0]+" shows where", "%s: %v", files[0], err)
	}
	p := *pp
	var written []backend.File
	var gaps []backend.Gap
	if pl, ok := be.(*plugin.Plugin); ok {
		// A plugin's failure is an error, not a gap on every scenario, and
		// the folder records which plugin wrote it.
		if written, gaps, err = pl.EmitPlan(&p); err != nil {
			return err
		}
		written = append(written, backend.File{Name: plugin.FormatFile, Data: []byte(pl.Name() + "\n")})
	} else {
		written, gaps = be.Emit(&p)
	}
	if gaps == nil {
		gaps = []backend.Gap{}
	}
	if *sourceOnly {
		if written, err = curl.SourceOnly(&p, written); err != nil {
			return err
		}
	}
	cleared := keepReview(*out, written, a.log)
	if err := backend.Write(*out, written); err != nil {
		return err
	}
	names := []string{}
	for _, f := range written {
		names = append(names, filepath.Join(*out, f.Name))
	}
	doc := map[string]any{"dir": *out, "files": names, "gaps": gaps}
	if cleared != "" {
		doc["status_cleared"] = cleared
	}
	err = a.result(doc, func(w io.Writer) {
		st := term.For(w)
		for _, n := range names {
			fmt.Fprintf(w, "%swrote %s\n", st.Mark("done"), st.Blue(n))
		}
		if cleared != "" {
			fmt.Fprintf(w, "cleared status %q: the tests changed, so the plan needs a new review\n", cleared)
		}
		for _, g := range gaps {
			fmt.Fprintf(w, "%sskipped %s\n", st.Mark("warning"), g)
		}
	})
	if err == nil && len(gaps) > 0 {
		return done(2)
	}
	return err
}

// toSource switches a folder from saved curl scripts to their source.
func (a *app) toSource(dir, out string) error {
	if out != "." && filepath.Clean(out) != filepath.Clean(dir) {
		return badInput("leave -o out: the folder is switched where it is", "%s is a test folder, not a Plan IR file", dir)
	}
	removed, err := curl.ToSource(dir)
	if err != nil {
		return err
	}
	for i, name := range removed {
		removed[i] = filepath.Join(dir, name)
	}
	file := filepath.Join(dir, curl.SourceFile)
	doc := map[string]any{"dir": dir, "files": []string{file}, "gaps": []backend.Gap{}, "removed": removed}
	return a.result(doc, func(w io.Writer) {
		st := term.For(w)
		fmt.Fprintf(w, "%swrote %s\n", st.Mark("done"), st.Blue(file))
		for _, n := range removed {
			fmt.Fprintf(w, "removed %s\n", n)
		}
	})
}

// keepReview carries the review fields of an existing proofstack.json over
// to the one being emitted, so emitting the same plan again doesn't undo an
// approval. The note always stays. The status stays only when every test
// file and the rest of proofstack.json (title, target, variables) come out
// unchanged; otherwise it is dropped and returned, because what was reviewed
// is no longer what will run.
func keepReview(dir string, files []backend.File, log io.Writer) (cleared string) {
	at := -1
	for i, f := range files {
		if f.Name == plan.MetaFile {
			at = i
		}
	}
	if at < 0 {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, plan.MetaFile))
	if err != nil {
		return "" // a new folder: nothing to keep
	}
	var old plan.Meta
	if err := json.Unmarshal(b, &old); err != nil {
		fmt.Fprintf(log, "proofstack: replacing %s, which isn't valid JSON (%v)\n", filepath.Join(dir, plan.MetaFile), err)
		return ""
	}
	if old.Status == "" && old.Note == "" {
		return ""
	}
	var m plan.Meta
	dec := json.NewDecoder(bytes.NewReader(files[at].Data))
	dec.DisallowUnknownFields()
	if dec.Decode(&m) != nil {
		return old.Status // a format's own fields this tool can't carry over: write its file as is
	}
	same := true
	for i, f := range files {
		if i != at {
			b, err := os.ReadFile(filepath.Join(dir, f.Name))
			same = same && err == nil && bytes.Equal(b, f.Data)
		}
	}
	rest := func(m plan.Meta) plan.Meta { m.Status, m.Note = "", ""; return m }
	same = same && reflect.DeepEqual(rest(old), rest(m))
	if m.Note == "" {
		m.Note = old.Note
	}
	if m.Status == "" {
		if same {
			m.Status = old.Status
		} else {
			cleared = old.Status
		}
	}
	out, _ := json.MarshalIndent(m, "", "  ") // a Meta always encodes
	files[at].Data = append(out, '\n')
	return cleared
}

func (a *app) read(args []string) error {
	fs := newFlags("read")
	from := fs.String("from", "", "test format of the files (default: found from the files)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if *from != "" {
		if _, err := testFormat(*from); err != nil {
			return err
		}
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	p, err := readTestPlan(dir, *from)
	if err != nil {
		return err
	}
	// Plan IR is JSON either way. <, > and & stay as they are, so emitting
	// what read prints writes the same files again.
	enc := json.NewEncoder(a.out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

func (a *app) pageModel(args []string) error {
	pos, err := a.flags(newFlags("json"), args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	p, err := reviewPlan(dir)
	if err != nil {
		return err
	}
	return a.writeJSON(p)
}

func (a *app) plan(args []string) error {
	fs := newFlags("plan")
	out := fs.String("o", "plan.html", "file to write")
	styleFlag := fs.String("style", "", "page style for this run: a built-in name, a name in proofstack-styles/, or a .css file (default: the repo's proofstack.config.json)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	st, err := pageStyle(dir, *styleFlag)
	if err != nil {
		return err
	}
	p, err := reviewPlan(dir)
	if err != nil {
		return err
	}
	html, err := planPage(dir, p, false, st)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, html, 0o644); err != nil {
		return err
	}
	return a.result(map[string]any{"file": *out, "scenarios": len(p.Scenarios), "steps": p.Steps}, func(w io.Writer) {
		st := term.For(w)
		fmt.Fprintf(w, "%swrote %s %s\n", st.Mark("done"), st.Blue(*out), st.Dim(fmt.Sprintf("(%s, %s)", plural(len(p.Scenarios), "scenario"), plural(p.Steps, "step"))))
	})
}

// runFile is where run saves its result by default, and where status and
// show look for the latest one.
func runFile(dir string) string { return filepath.Join(dir, ".proofstack", "run.json") }

// failingStep is a step that did not pass, cut down to what explains it.
type failingStep struct {
	Scenario string             `json:"scenario"`
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Status   string             `json:"status"`
	Expects  []run.ExpectResult `json:"expects,omitempty"`
	Error    string             `json:"error,omitempty"`
}

func failingSteps(r *run.Report) []failingStep {
	out := []failingStep{}
	for _, sc := range r.Scenarios {
		for _, st := range sc.Steps {
			if st.Status != run.Failed && st.Status != run.Errored {
				continue
			}
			f := failingStep{Scenario: sc.ID, ID: st.ID, Name: st.Name, Status: st.Status, Error: st.Error}
			for _, e := range st.Expects {
				if e.Status == run.Failed {
					f.Expects = append(f.Expects, e)
				}
			}
			out = append(out, f)
		}
	}
	return out
}

func (a *app) run(args []string) error {
	fs := newFlags("run")
	out := fs.String("o", "", "file to save the Run IR to (default DIR/.proofstack/run.json)")
	vars := fs.String("vars", "", "variables file (default: vars.env in the folder)")
	commit := fs.String("commit", "", "commit under test, saved with the run")
	htmlOut := fs.String("html", "", "also write the evidence page to this file")
	styleFlag := fs.String("style", "", "page style for this run: a built-in name, a name in proofstack-styles/, or a .css file (default: the repo's proofstack.config.json)")
	recordAs := fs.String("record", "", "film a walkthrough of the evidence page as gif, mp4 or png (screenshots)")
	recordMB := fs.Int("record-max-mb", int(record.DefaultMaxBytes>>20), "largest recording to keep, in MB; a bigger one is made smaller or dropped")
	stackFile := fs.String("stack", "", "the Envstack stack file for a plan with a requires block (default: envstack's own)")
	instName := fs.String("instance", "", "the Envstack instance for a plan with a requires block (default: envstack's own)")
	usageFile := fs.String("usage", "", "a usage file from proofstack usage collect, shown on the evidence page")
	mutationFile := fs.String("mutation", "", "a file from proofstack mutate, shown on the evidence page")
	rf := addReplayFlags(fs)
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if err := checkRecordFormat(*recordAs); err != nil {
		return err
	}
	cost, err := readUsageFlag(*usageFile)
	if err != nil {
		return err
	}
	mutation, err := readMutationFlag(*mutationFile)
	if err != nil {
		return err
	}
	if *recordMB <= 0 {
		return badInput("give --record-max-mb a whole number above 0", "--record-max-mb is %d", *recordMB)
	}
	styleDir := "."
	if len(pos) > 0 {
		styleDir = pos[0]
	}
	// The style matters only for the pages; a run that writes none
	// doesn't read it.
	var st *style.Style
	if *htmlOut != "" || *recordAs != "" {
		if st, err = pageStyle(styleDir, *styleFlag); err != nil {
			return err
		}
	}
	var res *folderRun
	var dir string
	var replayFiles, replayNotes []string
	var envs []envUsed
	if len(pos) == 1 && strings.EqualFold(filepath.Ext(pos[0]), ".xml") {
		// A JUnit report from another tool: read it, there is nothing to run.
		r, err := junit.ReadFile(pos[0], *commit)
		if err != nil {
			return badInput("give a JUnit XML report, or a folder of tests", "%v", err)
		}
		mask, err := reportMasker(*vars)
		if err != nil {
			return err
		}
		mask.Errors(r)
		res = &folderRun{report: r}
		if *recordAs != "" {
			return badInput("record a run of a test folder, not a JUnit report", "--record needs a test folder")
		}
		if len(rf.targets) > 0 {
			return badInput("replay a run of a test folder, not a JUnit report", "--replay needs a test folder")
		}
		if *out == "" {
			*out = filepath.Join(filepath.Dir(pos[0]), ".proofstack", "run.json")
		}
	} else {
		if dir, err = oneDir(pos, false); err != nil {
			return err
		}
		if *out == "" {
			*out = runFile(dir)
		}
		var shotsDir string
		if *recordAs != "" {
			// The browser tests' screenshots go here, for a UI recording.
			if shotsDir, err = os.MkdirTemp("", "proofstack-shots-"); err != nil {
				return err
			}
			defer os.RemoveAll(shotsDir)
		}
		// Replay attaches after the environment is up: ensure may start or
		// restart the services it follows.
		var sessions []replaySession
		ready := func() error {
			var err error
			sessions, err = rf.start(dir, *vars, a.log)
			return err
		}
		// Seed steps run envstack themselves: point them at the same stack.
		if *stackFile != "" {
			abs, err := filepath.Abs(*stackFile)
			if err != nil {
				return err
			}
			os.Setenv("ENVSTACK_FILE", abs)
		}
		if *instName != "" {
			os.Setenv("ENVSTACK_INSTANCE", *instName)
		}
		live := term.NewLive(a.log, "", !a.json)
		if live.Style().On() {
			live.Wait("running the tests in " + dir)
		}
		res, envs, err = runWithEnv(dir, runOpts{varsFile: *vars, commit: *commit, recordDir: shotsDir,
			stackFile: *stackFile, instance: *instName, log: a.log, ready: ready, replay: len(rf.targets) > 0})
		live.Stop(err == nil && res != nil && res.report != nil && res.report.Status == "passed")
		var bad *envUnhealthy
		if errors.As(err, &bad) {
			// Nothing ran and no replay started, so there is nothing to save.
			return a.envStopped(bad, envs)
		}
		var rp *run.Report
		var pl *plan.Plan
		var secrets []string
		if res != nil {
			rp, pl, secrets = res.report, res.plan, res.secrets
		}
		replayFiles, replayNotes = finishReplays(sessions, dir, rp, pl, secrets)
		if err != nil {
			return err
		}
		res.shotsDir = shotsDir
	}
	r := res.report
	r.Usage = cost
	r.Mutation = mutation
	if blocks := envBlocks(envs, run.NewMasker(res.secrets)); len(blocks) > 0 {
		r.Environment = blocks
	}
	if *recordAs != "" && *htmlOut == "" {
		*htmlOut = filepath.Join(dir, ".proofstack", "evidence.html")
	}
	var gaps []string
	if *htmlOut != "" && dir != "" {
		if gaps, err = gapsFor(dir, res.plan); err != nil {
			// Still write the page, but don't let a missing gaps box read as full coverage.
			fmt.Fprintf(a.log, "proofstack: could not check coverage for the evidence page: %v\n", err)
		}
	}
	// The recordings go into the run and the evidence page. A recording
	// that fails is part of the answer, not a second one.
	var recErr *cliError
	if *recordAs != "" {
		if err := recordRun(context.Background(), dir, *htmlOut, res.shotsDir, res.secrets, *recordAs, int64(*recordMB)<<20, r, res.plan, gaps, st); err != nil {
			recErr = asCLIError(err)
		}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	failing := failingSteps(r)
	doc := map[string]any{"status": r.Status, "summary": r.Summary, "file": *out, "failing": failing}
	if len(envs) > 0 {
		doc["environment"] = envs
	}
	if len(r.Recordings) > 0 {
		doc["recordings"] = r.Recordings
	}
	if recErr != nil {
		doc["recording_error"] = recErr
	}
	if len(replayFiles) > 0 {
		doc["replays"] = replayFiles
	}
	if len(replayNotes) > 0 {
		doc["replay_notes"] = replayNotes
	}
	if *htmlOut != "" {
		if err := writeEvidence(*htmlOut, r, res.plan, gaps, dir, st); err != nil {
			// The run itself is saved; keep its exit code and say what went wrong.
			fmt.Fprintf(a.log, "proofstack: could not write the evidence page: %v\n", err)
			*htmlOut = ""
		} else {
			doc["html"] = *htmlOut
		}
	}
	err = a.result(doc, func(w io.Writer) {
		st := term.For(w)
		if st.On() {
			printScenarios(w, st, r)
		}
		fmt.Fprintf(w, "%s%s: %s, %s, %s, %s. Saved %s\n", st.Mark(r.Status),
			st.Bold(st.State(r.Status)), countOf(st, r.Summary.Passed, "passed"), countOf(st, r.Summary.Failed, "failed"),
			countOf(st, r.Summary.Skipped, "skipped"), countOf(st, r.Summary.Errored, "errored"), st.Blue(*out))
		if *htmlOut != "" {
			fmt.Fprintf(w, "%sWrote the evidence page to %s\n", st.Mark("done"), st.Blue(*htmlOut))
		}
		for _, rec := range r.Recordings {
			fmt.Fprintln(w, describeRecording(rec))
		}
		for _, f := range replayFiles {
			fmt.Fprintf(w, "Saved the replay to %s\n", f)
		}
		for _, n := range replayNotes {
			fmt.Fprintln(w, n)
		}
		if recErr != nil {
			fmt.Fprintf(w, "Could not record the run: %s\n  fix: %s\n", recErr.Message, recErr.Fix)
		}
		for _, f := range failing {
			fmt.Fprintf(w, "  %s%s %s %s\n", st.Mark(f.Status), st.State(f.Status), st.Purple(f.ID), f.Name)
			for _, e := range f.Expects {
				if len(e.Expected) == 0 && e.Message != "" {
					// a native check: the back end's own words say what failed
					fmt.Fprintf(w, "    %s\n", strings.ReplaceAll(e.Message, "\n", "\n      "))
					continue
				}
				fmt.Fprintf(w, "    expected %s %s %s, got %s\n", subjectOf(e.Subject, e.Name, e.Path), e.Op, st.Green(string(e.Expected)), st.Red(string(e.Actual)))
			}
			if f.Error != "" {
				fmt.Fprintf(w, "    %s\n", strings.ReplaceAll(f.Error, "\n", "\n    "))
			}
		}
	})
	if err != nil {
		return err
	}
	if res.err != nil {
		return res.err
	}
	if r.Status != run.Passed {
		return done(1)
	}
	// A run that passed but couldn't be recorded is still a failed command:
	// whoever asked for the recording is waiting for it. The answer above
	// already says why, so only the exit code is left.
	if recErr != nil {
		return done(recErr.Code)
	}
	return nil
}

// planPage renders the plan page, with the coverage gaps against the
// folder's spec at the top when it has one.
func planPage(dir string, p *hurl.Plan, live bool, st *style.Style) ([]byte, error) {
	ir, err := readTestPlan(dir, "")
	if err != nil {
		return nil, err
	}
	gaps, err := gapsFor(dir, ir)
	if err != nil {
		return nil, err
	}
	data := struct {
		*hurl.Plan
		Gaps []string `json:"gaps,omitempty"`
	}{p, gaps}
	meta := render.Meta{
		Title: p.Title, Ticket: p.Ticket, Status: p.Status,
		Summary: plural(len(p.Scenarios), "scenario") + ", " + plural(p.Steps, "step"),
	}
	page, err := render.PlanPage(meta, data, live)
	if err != nil {
		return nil, err
	}
	return style.Apply(page, st), nil
}

// pageStyle resolves the style for pages of the test folder dir: flag if
// given, else the repo's proofstack.config.json, else $PROOFSTACK_STYLE.
func pageStyle(dir, flag string) (*style.Style, error) {
	st, err := style.Resolve(dir, flag)
	var se *style.Error
	if errors.As(err, &se) {
		return nil, badInput(se.Fix, "%s", err.Error())
	}
	return st, err
}

// writeEvidence writes the evidence page. dir is the test folder that the
// run's attachment paths are relative to.
func writeEvidence(path string, r *run.Report, p *plan.Plan, gaps []string, dir string, st *style.Style) error {
	html, err := render.EvidencePage(r, p, gaps, dir)
	if err != nil {
		return err
	}
	html = style.Apply(html, st)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, html, 0o644)
}

// evidence renders a saved run as one HTML page.
func (a *app) evidence(args []string) error {
	fs := newFlags("evidence")
	out := fs.String("o", "", "file to write (default evidence.html beside the run file)")
	planDir := fs.String("plan", "", "test folder, so steps also show the request they sent")
	usageFile := fs.String("usage", "", "a usage file from proofstack usage collect, shown on the page")
	mutationFile := fs.String("mutation", "", "a file from proofstack mutate, shown on the page")
	styleFlag := fs.String("style", "", "page style for this run: a built-in name, a name in proofstack-styles/, or a .css file (default: the repo's proofstack.config.json)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("give one Run IR file, such as DIR/.proofstack/run.json", "give one run file")
	}
	var r run.Report
	if err := readJSONFile(pos[0], run.Schema, &r); err != nil {
		return err
	}
	if *usageFile != "" {
		if r.Usage, err = readUsageFlag(*usageFile); err != nil {
			return err
		}
	}
	if *mutationFile != "" {
		if r.Mutation, err = readMutationFlag(*mutationFile); err != nil {
			return err
		}
	}
	var p *plan.Plan
	var gaps []string
	if *planDir != "" {
		if p, err = readTestPlan(*planDir, ""); err != nil {
			return err
		}
		if gaps, err = gapsFor(*planDir, p); err != nil {
			return err
		}
	}
	if *out == "" {
		*out = filepath.Join(filepath.Dir(pos[0]), "evidence.html")
	}
	// Attachment paths are relative to the test folder: the --plan folder,
	// else the folder that holds .proofstack/run.json.
	dir := *planDir
	if dir == "" {
		dir = filepath.Dir(pos[0])
		if filepath.Base(dir) == ".proofstack" {
			dir = filepath.Dir(dir)
		}
	}
	st, err := pageStyle(dir, *styleFlag)
	if err != nil {
		return err
	}
	if err := writeEvidence(*out, &r, p, gaps, dir, st); err != nil {
		return err
	}
	return a.result(map[string]any{"file": *out, "status": r.Status, "summary": r.Summary}, func(w io.Writer) {
		fmt.Fprintf(w, "wrote %s (%s)\n", *out, r.Status)
	})
}

func firstNonEmpty(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			return strings.TrimSpace(l)
		}
	}
	return "no output"
}

func subjectOf(subject, name, path string) string {
	switch {
	case name != "":
		return subject + " " + name
	case path != "":
		return path
	}
	return subject
}

func (a *app) serve(args []string) error {
	fs := newFlags("serve")
	addr := fs.String("addr", "127.0.0.1:8088", "address to listen on")
	styleFlag := fs.String("style", "", "page style: a built-in name, a name in proofstack-styles/, or a .css file (default: the repo's proofstack.config.json)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	if format, err := folderFormat(dir); err != nil {
		return err
	} else if format != "hurl" {
		return badInput("use proofstack plan -o plan.html for a page to share, or emit the plan as Hurl to review it live",
			"serve runs steps with Hurl, and %s holds %s tests", dir, format)
	}
	if _, err := hurl.LoadPlan(dir); err != nil {
		return err
	}
	logger := log.New(a.log, "", log.LstdFlags)
	// Finding Hurl may download it or pull its image, so the page doesn't
	// wait for it; the first Run waits instead.
	go func() {
		if h, err := hurl.Find(context.Background()); err != nil {
			logger.Printf("warning: %v, so Run will not work until one does", err)
		} else if h.Note != "" {
			logger.Printf("warning: %s", h.Note)
		}
	}()
	page := func(p *hurl.Plan) ([]byte, error) {
		st, err := pageStyle(dir, *styleFlag) // re-read so a style change shows on reload
		if err != nil {
			return nil, err
		}
		return planPage(dir, p, true, st)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := hurl.LoadPlan(dir) // re-read so edits show on reload
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		html, err := page(p)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(html)
	})
	mux.HandleFunc("GET /api/plan", func(w http.ResponseWriter, r *http.Request) {
		p, err := hurl.LoadPlan(dir)
		if err != nil {
			httpJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		httpJSON(w, 200, p)
	})
	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			File  string `json:"file"`
			Entry int    `json:"entry"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			httpJSON(w, 400, map[string]string{"error": "bad request"})
			return
		}
		res, err := hurl.RunStep(r.Context(), dir, in.File, in.Entry)
		if err != nil {
			httpJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		httpJSON(w, 200, res)
	})
	url := "http://" + *addr
	if err := a.result(map[string]string{"url": url, "dir": dir}, func(w io.Writer) {
		fmt.Fprintf(w, "proofstack: %s on %s\n", dir, url)
	}); err != nil {
		return err
	}
	return http.ListenAndServe(*addr, mux)
}

func httpJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// reportMasker hides secrets in a report another tool wrote: the values of
// secret-named variables in the vars file and in PROOFSTACK_VAR_ variables,
// plus anything that looks like a token.
func reportMasker(varsFile string) (*run.Masker, error) {
	var secrets []string
	if varsFile != "" {
		vars, err := plan.ReadVarsFile(varsFile)
		if err != nil {
			return nil, err
		}
		for _, kv := range vars {
			if run.SecretName(kv[0]) {
				secrets = append(secrets, kv[1])
			}
		}
	}
	for _, e := range os.Environ() {
		name, value, _ := strings.Cut(e, "=")
		if n, ok := strings.CutPrefix(name, "PROOFSTACK_VAR_"); ok && run.SecretName(n) {
			secrets = append(secrets, value)
		}
	}
	return run.NewMasker(secrets), nil
}

// countOf is "3 passed", colored by what the word means when the count
// isn't zero.
func countOf(st term.Style, n int, word string) string {
	t := fmt.Sprintf("%d %s", n, word)
	switch {
	case n == 0:
		return st.Dim(t)
	case word == "passed":
		return st.Green(t)
	case word == "failed", word == "errored":
		return st.Red(t)
	}
	return st.Dim(t)
}

// printScenarios lists each scenario with a mark and its step count, for
// people at a terminal. Plain output leaves it out.
func printScenarios(w io.Writer, st term.Style, r *run.Report) {
	for _, sc := range r.Scenarios {
		passed := 0
		for _, s := range sc.Steps {
			if s.Status == "passed" {
				passed++
			}
		}
		fmt.Fprintf(w, "  %s%s %s %s\n", st.Mark(sc.Status), st.Purple(sc.ID), sc.Title,
			st.Dim(fmt.Sprintf("%d/%d steps · %s", passed, len(sc.Steps), (time.Duration(sc.DurationMs)*time.Millisecond).Round(time.Millisecond))))
	}
	fmt.Fprintln(w)
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/coverage"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

// Stages of the loop, in order. status reports the first one not done.
const (
	stageNoSpec      = "no_spec"
	stageSpecIssues  = "spec_issues"
	stageNoPlan      = "no_plan"
	stageNotApproved = "plan_not_approved"
	stageNotRun      = "not_run"
	stageStale       = "run_out_of_date"
	stageFailing     = "tests_failing"
	stagePassing     = "all_passing"
)

// loop is what status and show know about one test folder.
type loop struct {
	dir      string
	specPath string
	spec     *spec.Doc
	meta     hurl.Meta
	plan     *plan.Plan // nil when the folder has no test files
	runPath  string
	run      *run.Report
	stale    bool // the tests changed since the run
}

func loadLoop(dir, runPath string) (*loop, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, badInput("give the folder that holds the tests, not a file", "%s is not a folder", dir)
	}
	l := &loop{dir: dir, runPath: runPath}
	if l.runPath == "" {
		l.runPath = runFile(dir)
	}
	if l.meta, err = hurl.ReadMeta(dir); err != nil {
		return nil, err
	}
	l.specPath = findSpec(dir, l.meta.Spec)
	if l.specPath != "" {
		if l.spec, err = readSpecOrIssue(l.specPath); err != nil {
			return nil, err
		}
	}
	p, err := readTestPlan(dir, "")
	switch {
	case errors.Is(err, errNoTests):
	case err != nil:
		return nil, err
	case len(p.Scenarios) > 0:
		l.plan = p
	}
	b, err := os.ReadFile(l.runPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var r run.Report
		if err := json.Unmarshal(b, &r); err != nil || r.Schema != run.Schema {
			return nil, badInput("delete it and run the tests again", "%s is not a Run IR file", l.runPath)
		}
		l.run = &r
		l.stale = l.plan != nil && r.Plan.Hash != "" && r.Plan.Hash != hurl.PlanHash(l.plan)
	}
	return l, nil
}

// findSpec finds the spec for a test folder: the path proofstack.json names
// (as given, then relative to the folder), then a file of that name in the
// folder, then spec.md or spec.feature in the folder.
func findSpec(dir, named string) string {
	tries := []string{filepath.Join(dir, "spec.md"), filepath.Join(dir, "spec.feature")}
	if named != "" {
		tries = append([]string{named, filepath.Join(dir, named), filepath.Join(dir, filepath.Base(named))}, tries...)
	}
	for _, p := range tries {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return filepath.Clean(p)
		}
	}
	return ""
}

type statusDoc struct {
	Dir     string      `json:"dir"`
	Stage   string      `json:"stage"`
	Summary string      `json:"summary"`
	Next    string      `json:"next"`
	Why     string      `json:"why"`
	Spec    *specState  `json:"spec"`
	Plan    *planState  `json:"plan"`
	Run     *runState   `json:"run"`
	Failing []failingID `json:"failing,omitempty"`
}

type specState struct {
	File         string `json:"file"`
	Requirements int    `json:"requirements"`
	Issues       int    `json:"issues"`
}

type planState struct {
	Title     string   `json:"title"`
	Ticket    string   `json:"ticket,omitempty"`
	Scenarios int      `json:"scenarios"`
	Steps     int      `json:"steps"`
	Status    string   `json:"status,omitempty"`
	Approved  bool     `json:"approved"`
	Uncovered []string `json:"uncovered,omitempty"` // requirements no scenario covers
}

type runState struct {
	File      string      `json:"file"`
	Status    string      `json:"status"`
	Summary   run.Summary `json:"summary"`
	StartedAt string      `json:"started_at"`
	Stale     bool        `json:"stale"`
}

type failingID struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (l *loop) status() statusDoc {
	d := statusDoc{Dir: l.dir}
	q := quoteDir(l.dir)
	if l.spec != nil {
		d.Spec = &specState{File: l.specPath, Requirements: len(l.spec.Requirements), Issues: len(l.spec.Issues)}
	}
	if l.plan != nil {
		steps := 0
		for _, sc := range l.plan.Scenarios {
			steps += len(sc.Steps)
		}
		d.Plan = &planState{Title: l.plan.Title, Ticket: l.plan.Ticket, Scenarios: len(l.plan.Scenarios), Steps: steps,
			Status: l.meta.Status, Approved: l.meta.Approved(), Uncovered: l.uncovered()}
	}
	if l.run != nil {
		d.Run = &runState{File: l.runPath, Status: l.run.Status, Summary: l.run.Summary,
			StartedAt: l.run.StartedAt.Format("2006-01-02T15:04:05Z07:00"), Stale: l.stale}
	}
	switch {
	case l.spec == nil && l.plan == nil:
		d.Stage, d.Summary = stageNoSpec, "No spec and no tests yet."
		d.Next = "proofstack spec read --strict " + filepath.Join(q, "spec.md")
		d.Why = "Write the requirements in EARS in spec.md (or as Gherkin in spec.feature), then read them to check every line."
	case l.spec != nil && len(l.spec.Issues) > 0:
		d.Stage, d.Summary = stageSpecIssues, fmt.Sprintf("The spec has %s to fix.", plural(len(l.spec.Issues), "issue"))
		d.Next = "proofstack spec read --strict " + quoteDir(l.specPath)
		d.Why = "Each issue comes with a suggested EARS rewrite."
	case l.plan == nil:
		d.Stage, d.Summary = stageNoPlan, fmt.Sprintf("The spec has %s and no tests yet.", plural(len(l.spec.Requirements), "requirement"))
		d.Next = "proofstack emit -o " + q + " plan.json"
		d.Why = "Write Plan IR (proofstack schema plan) with a scenario for each requirement, then emit it as test files."
	case !l.meta.Approved():
		d.Stage, d.Summary = stageNotApproved, fmt.Sprintf("The plan (%s, %s) waits for review.", plural(d.Plan.Scenarios, "scenario"), plural(d.Plan.Steps, "step"))
		d.Next = "proofstack plan -o plan.html " + q
		d.Why = "Share the plan page for review. Once it is approved, set \"status\": \"Approved\" in proofstack.json."
	case l.run == nil:
		d.Stage, d.Summary = stageNotRun, "The plan is approved and has not been run."
		d.Next = "proofstack run " + q
		d.Why = "Run the tests to get evidence."
	case l.stale:
		d.Stage, d.Summary = stageStale, "The tests changed since the last run."
		d.Next = "proofstack run " + q
		d.Why = "The saved result is for an older version of the tests."
	case l.run.Status != run.Passed:
		for _, f := range failingSteps(l.run) {
			d.Failing = append(d.Failing, failingID{ID: f.ID, Name: f.Name, Status: f.Status})
		}
		d.Stage = stageFailing
		d.Summary = fmt.Sprintf("%d of %d steps did not pass.", l.run.Summary.Failed+l.run.Summary.Errored, total(l.run.Summary))
		if len(d.Failing) > 0 {
			d.Next = "proofstack show " + d.Failing[0].ID + " " + q
		} else {
			d.Next = "proofstack run " + q
		}
		d.Why = "See what was expected and what came back, fix the code or the test, then run again."
	default:
		d.Stage, d.Summary = stagePassing, fmt.Sprintf("All %s passed.", plural(total(l.run.Summary), "step"))
		d.Next = "proofstack validate " + quoteDir(l.runPath)
		d.Why = "The run is the evidence; attach it to the ticket and the pull request."
	}
	return d
}

func total(s run.Summary) int { return s.Passed + s.Failed + s.Skipped + s.Errored }

// uncovered lists the spec's requirements that no scenario or step covers.
func (l *loop) uncovered() []string {
	if l.spec == nil || l.plan == nil {
		return nil
	}
	var out []string
	for _, q := range coverage.Build(l.spec, l.plan, nil).Requirements {
		if !q.Covered {
			out = append(out, q.ID)
		}
	}
	return out
}

func quoteDir(p string) string {
	if strings.ContainsAny(p, " '\"$`\\") {
		return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
	}
	return p
}

func (a *app) status(args []string) error {
	fs := newFlags("status")
	runPath := fs.String("run", "", "Run IR file to read (default DIR/.proofstack/run.json)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, true)
	if err != nil {
		return err
	}
	l, err := loadLoop(dir, *runPath)
	if err != nil {
		return err
	}
	d := l.status()
	return a.result(d, func(w io.Writer) {
		st := term.For(w)
		fmt.Fprintf(w, "%s: %s\n", st.Bold(st.Blue(d.Stage)), d.Summary)
		if d.Spec != nil {
			fmt.Fprintf(w, "  spec  %s: %s, %s\n", d.Spec.File, plural(d.Spec.Requirements, "requirement"), plural(d.Spec.Issues, "issue"))
		} else {
			fmt.Fprintln(w, "  spec  none found")
		}
		if d.Plan != nil {
			approved := "not approved"
			if d.Plan.Approved {
				approved = "approved"
			}
			fmt.Fprintf(w, "  plan  %s, %s, %s", plural(d.Plan.Scenarios, "scenario"), plural(d.Plan.Steps, "step"), approved)
			if d.Plan.Status != "" {
				fmt.Fprintf(w, " (%s)", d.Plan.Status)
			}
			fmt.Fprintln(w)
			if len(d.Plan.Uncovered) > 0 {
				fmt.Fprintf(w, "        not covered by any scenario: %s\n", strings.Join(d.Plan.Uncovered, ", "))
			}
		} else {
			fmt.Fprintln(w, "  plan  no test files")
		}
		if d.Run != nil {
			stale := ""
			if d.Run.Stale {
				stale = ", tests changed since"
			}
			fmt.Fprintf(w, "  run   %s at %s: %d passed, %d failed, %d skipped, %d errored%s\n", st.State(d.Run.Status), d.Run.StartedAt,
				d.Run.Summary.Passed, d.Run.Summary.Failed, d.Run.Summary.Skipped, d.Run.Summary.Errored, stale)
		} else {
			fmt.Fprintln(w, "  run   not run yet")
		}
		for _, f := range d.Failing {
			fmt.Fprintf(w, "        %s %s %s\n", st.State(f.Status), st.Purple(f.ID), f.Name)
		}
		fmt.Fprintf(w, "%s %s\n      %s\n", st.Amber("next:"), st.Bold(d.Next), st.Dim(d.Why))
	})
}

// showDoc is one requirement, scenario or step with everything known about it.
type showDoc struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"` // requirement, scenario or step
	Requirement *spec.Requirement `json:"requirement,omitempty"`
	SpecScene   *spec.Scenario    `json:"spec_scenario,omitempty"`
	Scenario    *plan.Scenario    `json:"scenario,omitempty"`
	Step        *plan.Step        `json:"step,omitempty"`
	Covered     []coverItem       `json:"covered_by,omitempty"`
	Result      any               `json:"result"` // run.Scenario or run.Step from the latest run, or null
	RunFile     string            `json:"run_file,omitempty"`
	Stale       bool              `json:"stale,omitempty"`
}

type coverItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status,omitempty"` // from the latest run
}

func (a *app) show(args []string) error {
	fs := newFlags("show")
	runPath := fs.String("run", "", "Run IR file to read (default DIR/.proofstack/run.json)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 || len(pos) > 2 {
		return badInput("give an id such as REQ-1, SC-2 or SC-2.1, then the test folder (default: here)", "give one id")
	}
	dir, err := oneDir(pos[1:], true)
	if err != nil {
		return err
	}
	l, err := loadLoop(dir, *runPath)
	if err != nil {
		return err
	}
	d, ok := l.find(strings.TrimSpace(pos[0]))
	if !ok {
		return badInput("run proofstack status "+quoteDir(dir)+" to see the ids, or proofstack read "+quoteDir(dir), "no requirement, scenario or step %q in %s", pos[0], dir)
	}
	return a.result(d, func(w io.Writer) { d.print(w) })
}

func (l *loop) find(id string) (showDoc, bool) {
	d := showDoc{ID: id, Stale: l.stale}
	if l.run != nil {
		d.RunFile = l.runPath
	}
	if l.spec != nil {
		for i, r := range l.spec.Requirements {
			if strings.EqualFold(r.ID, id) {
				d.ID, d.Kind, d.Requirement = r.ID, "requirement", &l.spec.Requirements[i]
				d.Covered = l.coveredBy(r.ID)
				return d, true
			}
		}
	}
	if l.plan != nil {
		for i := range l.plan.Scenarios {
			sc := &l.plan.Scenarios[i]
			if strings.EqualFold(sc.ID, id) {
				d.ID, d.Kind, d.Scenario = sc.ID, "scenario", sc
				d.SpecScene = l.specScenario(sc.ID)
				if r := l.runScenario(sc.ID); r != nil {
					d.Result = r
				}
				return d, true
			}
			for j := range sc.Steps {
				st := &sc.Steps[j]
				if strings.EqualFold(st.ID, id) {
					d.ID, d.Kind, d.Step = st.ID, "step", st
					if r := l.runStep(sc.ID, st.ID); r != nil {
						d.Result = r
					}
					return d, true
				}
			}
		}
	}
	if s := l.specScenario(id); s != nil {
		d.ID, d.Kind, d.SpecScene = s.ID, "scenario", s
		return d, true
	}
	return d, false
}

// coveredBy lists the plan's scenarios and steps that cover a requirement,
// with their status in the latest run. A step is listed only when its
// scenario does not cover the requirement as a whole.
func (l *loop) coveredBy(req string) []coverItem {
	var out []coverItem
	if l.plan == nil {
		return out
	}
	for _, sc := range l.plan.Scenarios {
		if contains(sc.Covers, req) {
			out = append(out, coverItem{ID: sc.ID, Title: sc.Title, Status: l.scenarioStatus(sc.ID)})
			continue
		}
		for _, st := range sc.Steps {
			if contains(st.Covers, req) {
				it := coverItem{ID: st.ID, Title: st.Name}
				if r := l.runStep(sc.ID, st.ID); r != nil {
					it.Status = r.Status
				}
				out = append(out, it)
			}
		}
	}
	return out
}

func (l *loop) specScenario(id string) *spec.Scenario {
	if l.spec == nil {
		return nil
	}
	for i := range l.spec.Scenarios {
		if strings.EqualFold(l.spec.Scenarios[i].ID, id) {
			return &l.spec.Scenarios[i]
		}
	}
	return nil
}

func (l *loop) runScenario(id string) *run.Scenario {
	if l.run == nil {
		return nil
	}
	for i := range l.run.Scenarios {
		if l.run.Scenarios[i].ID == id {
			return &l.run.Scenarios[i]
		}
	}
	return nil
}

func (l *loop) scenarioStatus(id string) string {
	if r := l.runScenario(id); r != nil {
		return r.Status
	}
	return ""
}

func (l *loop) runStep(scenario, id string) *run.Step {
	if r := l.runScenario(scenario); r != nil {
		for i := range r.Steps {
			if r.Steps[i].ID == id {
				return &r.Steps[i]
			}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (d showDoc) print(w io.Writer) {
	switch {
	case d.Requirement != nil:
		r := d.Requirement
		fmt.Fprintf(w, "%s (requirement", r.ID)
		if r.Pattern != "" {
			fmt.Fprintf(w, ", %s", r.Pattern)
		}
		fmt.Fprintf(w, ")\n  %s\n", r.Text)
		if len(d.Covered) == 0 {
			fmt.Fprintln(w, "  not covered by any scenario or step")
		}
		for _, c := range d.Covered {
			fmt.Fprintf(w, "  covered by %s %s: %s\n", c.ID, c.Title, orNotRun(c.Status))
		}
	case d.Step != nil:
		st := d.Step
		fmt.Fprintf(w, "%s %s (step, %s)\n", st.ID, st.Name, st.Kind)
		if st.Request != nil {
			fmt.Fprintf(w, "  %s %s\n", st.Request.Method, st.Request.URL)
		}
		for _, e := range st.Expect {
			fmt.Fprintf(w, "  expect %s\n", expectLine(e.Subject, e.Name, e.Path, e.Op, e.Value))
		}
		d.printResult(w)
	default:
		title, covers := "", []string(nil)
		if d.Scenario != nil {
			title, covers = d.Scenario.Title, d.Scenario.Covers
		} else if d.SpecScene != nil {
			title, covers = d.SpecScene.Title, d.SpecScene.Covers
		}
		fmt.Fprintf(w, "%s %s (scenario)\n", d.ID, title)
		if len(covers) > 0 {
			fmt.Fprintf(w, "  covers %s\n", strings.Join(covers, ", "))
		}
		if s := d.SpecScene; s != nil {
			for _, g := range s.Given {
				fmt.Fprintf(w, "  given %s\n", g)
			}
			for _, x := range s.When {
				fmt.Fprintf(w, "  when %s\n", x)
			}
			for _, x := range s.Then {
				fmt.Fprintf(w, "  then %s\n", x)
			}
		}
		if d.Scenario != nil {
			for _, st := range d.Scenario.Steps {
				fmt.Fprintf(w, "  step %s %s\n", st.ID, st.Name)
			}
		}
		d.printResult(w)
	}
}

func (d showDoc) printResult(w io.Writer) {
	stale := ""
	if d.Stale {
		stale = " (the tests changed since this run)"
	}
	switch r := d.Result.(type) {
	case *run.Step:
		fmt.Fprintf(w, "latest run: %s%s\n", r.Status, stale)
		for _, e := range r.Expects {
			if e.Status == run.Passed {
				continue
			}
			if len(e.Expected) == 0 && e.Message != "" {
				fmt.Fprintf(w, "  %s\n", strings.ReplaceAll(e.Message, "\n", "\n    "))
				continue
			}
			fmt.Fprintf(w, "  %s: expected %s, got %s\n", expectLine(e.Subject, e.Name, e.Path, e.Op, nil), raw(e.Expected), raw(e.Actual))
		}
		if r.Error != "" {
			fmt.Fprintf(w, "  error: %s\n", r.Error)
		}
	case *run.Scenario:
		fmt.Fprintf(w, "latest run: %s%s\n", r.Status, stale)
		for _, st := range r.Steps {
			fmt.Fprintf(w, "  %s %s %s\n", st.Status, st.ID, st.Name)
		}
	default:
		fmt.Fprintln(w, "latest run: not run")
	}
}

func orNotRun(s string) string {
	if s == "" {
		return "not run"
	}
	return s
}

func raw(b json.RawMessage) string {
	if len(b) == 0 {
		return "nothing"
	}
	return string(b)
}

func expectLine(subject, name, path, op string, value json.RawMessage) string {
	parts := []string{subject}
	if name != "" {
		parts = append(parts, name)
	}
	if path != "" {
		parts = append(parts, path)
	}
	parts = append(parts, op)
	if len(value) > 0 {
		parts = append(parts, string(value))
	}
	return strings.Join(parts, " ")
}

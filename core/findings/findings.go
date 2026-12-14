// Package findings checks a review's findings by running them again.
//
// A proven-only review (HONEY-226) has reviewers try to break a PR. A
// finding counts only when it comes with the command that shows it and the
// output the PR's intent requires. Run reruns every command, keeps the
// findings that still fail, merges the ones that share a root cause and
// drops the rest, each with the reason.
package findings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/spec/ears"
	"github.com/JustinTurkaly/proofstack/schema"
)

// Schema names the findings file format.
const Schema = "proofstack.findings/v1"

// Kinds of finding.
const (
	KindBug                = "bug"
	KindMissingRequirement = "missing-requirement"
)

// File is what the reviewers hand in.
type File struct {
	Schema   string    `json:"schema"`
	PR       string    `json:"pr,omitempty"`
	Intent   string    `json:"intent,omitempty"` // what the PR is for, from its description and tickets
	Findings []Finding `json:"findings"`
}

// Finding is one reviewer's claim that the PR is broken.
type Finding struct {
	ID        string `json:"id"`
	Reviewer  string `json:"reviewer,omitempty"`
	Title     string `json:"title"`
	Kind      string `json:"kind,omitempty"` // bug (default) or missing-requirement
	RootCause string `json:"root_cause,omitempty"`
	// Command is the shell command that shows the problem, and Want the
	// output the PR's intent requires. With no command a finding is a
	// remark, and remarks are dropped.
	Command string `json:"command,omitempty"`
	Want    *Want  `json:"want,omitempty"`
	Printed string `json:"printed,omitempty"` // what the reviewer saw when it ran the command
	// A missing requirement comes with an EARS line and a plan step for it.
	EARS     string          `json:"ears,omitempty"`
	PlanStep json.RawMessage `json:"plan_step,omitempty"`
}

// Want is the output the intent requires. The finding reproduces when the
// rerun breaks any part of it.
type Want struct {
	ExitCode       *int     `json:"exit_code,omitempty"`
	OutputContains []string `json:"output_contains,omitempty"`
	OutputLacks    []string `json:"output_lacks,omitempty"`
}

// Check reports what makes a findings file unusable. A finding with no
// command is not a problem here: Run drops it as unproven.
func Check(f *File) []schema.Error {
	var errs []schema.Error
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	if f.Schema != Schema {
		add("$.schema", fmt.Sprintf("schema is %q, not %q", f.Schema, Schema), fmt.Sprintf("set \"schema\": %q", Schema))
	}
	seen := map[string]bool{}
	for i, fd := range f.Findings {
		p := fmt.Sprintf("$.findings[%d]", i)
		switch {
		case fd.ID == "":
			add(p+".id", "the finding has no id", "give each finding an id, such as F1")
		case seen[fd.ID]:
			add(p+".id", fmt.Sprintf("%s is used twice", fd.ID), "give each finding its own id")
		}
		seen[fd.ID] = true
		if strings.TrimSpace(fd.Title) == "" {
			add(p+".title", "the finding has no title", "say in a few words what is broken")
		}
		if fd.Kind != "" && fd.Kind != KindBug && fd.Kind != KindMissingRequirement {
			add(p+".kind", fmt.Sprintf("kind %q is not bug or missing-requirement", fd.Kind), "use bug or missing-requirement")
		}
		if fd.Command != "" && (fd.Want == nil || (fd.Want.ExitCode == nil && len(fd.Want.OutputContains) == 0 && len(fd.Want.OutputLacks) == 0)) {
			add(p+".want", "the finding has a command but not the output the PR's intent requires", "add want with exit_code, output_contains or output_lacks")
		}
		if fd.Kind != KindMissingRequirement {
			continue
		}
		if strings.TrimSpace(fd.EARS) == "" {
			add(p+".ears", "a missing requirement needs the EARS line that would add it", "add ears, such as \"When X, the tool shall Y.\"")
		} else if _, _, issue := ears.Classify(fd.EARS); issue != nil {
			add(p+".ears", "the proposed requirement isn't EARS: "+issue.Message, issue.Fix)
		}
		if len(fd.PlanStep) == 0 {
			add(p+".plan_step", "a missing requirement needs the plan step that would test it", "add plan_step, a Plan IR step")
		} else if msg := checkStep(fd.PlanStep); msg != "" {
			add(p+".plan_step", "the proposed plan step isn't a usable Plan IR step: "+msg, "write it as a Plan IR step with id, kind, name and what it runs")
		}
	}
	return errs
}

// checkStep holds a proposed step to the plan's schema and checks, inside
// a one-scenario plan named after the step's id.
func checkStep(raw json.RawMessage) string {
	var st plan.Step
	if err := json.Unmarshal(raw, &st); err != nil {
		return err.Error()
	}
	scID := "SC-new"
	if i := strings.Index(st.ID, "."); i > 0 {
		scID = st.ID[:i]
	}
	id, _ := json.Marshal(scID)
	doc := fmt.Sprintf(`{"schema":%q,"title":"proposed","scenarios":[{"id":%s,"title":"proposed","steps":[%s]}]}`, plan.Schema, id, raw)
	if errs, err := schema.Validate([]byte(doc)); err != nil {
		return err.Error()
	} else if len(errs) > 0 {
		return strings.Replace(errs[0].Path, "$.scenarios[0].steps[0]", "plan_step", 1) + ": " + errs[0].Message
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "proposed", Scenarios: []plan.Scenario{{ID: scID, Title: "proposed", Steps: []plan.Step{st}}}}
	if errs := plan.Check(p); len(errs) > 0 {
		return errs[0].Message
	}
	return ""
}

// Report is what survived the rerun.
type Report struct {
	PR       string    `json:"pr,omitempty"`
	Kept     []Kept    `json:"kept"`
	Dropped  []Dropped `json:"dropped"`
	Summary  Summary   `json:"summary"`
	Blocking bool      `json:"blocking"` // a kept finding blocks the merge
}

// Summary counts the findings.
type Summary struct {
	Findings int `json:"findings"`
	Kept     int `json:"kept"`   // after merging shared root causes
	Merged   int `json:"merged"` // findings folded into another
	Dropped  int `json:"dropped"`
}

// Kept is a finding that still fails, with every finding that shares its
// root cause folded in.
type Kept struct {
	ID        string          `json:"id"`
	IDs       []string        `json:"ids"`
	Title     string          `json:"title"`
	Kind      string          `json:"kind"`
	RootCause string          `json:"root_cause,omitempty"`
	Reviewers []string        `json:"reviewers,omitempty"`
	Repros    []Repro         `json:"repros"`
	EARS      string          `json:"ears,omitempty"`
	PlanStep  json.RawMessage `json:"plan_step,omitempty"`
}

// Repro is one rerun that failed.
type Repro struct {
	Finding  string   `json:"finding"`
	Command  string   `json:"command"`
	ExitCode int      `json:"exit_code"`
	Output   string   `json:"output"`
	Broken   []string `json:"broken"` // which parts of want the output broke
}

// Dropped is a finding left out, and why.
type Dropped struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// Options say where and how long to run each command.
type Options struct {
	Dir     string
	Timeout time.Duration
}

// maxOutput is how much of a command's output a report keeps.
const maxOutput = 2000

// Run reruns every finding's command and sorts the findings into kept and
// dropped. Check the file first.
func Run(f *File, o Options) *Report {
	if o.Timeout <= 0 {
		o.Timeout = time.Minute
	}
	r := &Report{PR: f.PR, Kept: []Kept{}, Dropped: []Dropped{}}
	group := map[string]int{} // root cause -> index in r.Kept
	for _, fd := range f.Findings {
		if strings.TrimSpace(fd.Command) == "" {
			r.Dropped = append(r.Dropped, Dropped{fd.ID, fd.Title, "no command shows it, so it is a remark, not a finding"})
			continue
		}
		rep, err := rerun(fd, o)
		if err != nil {
			r.Dropped = append(r.Dropped, Dropped{fd.ID, fd.Title, err.Error()})
			continue
		}
		if len(rep.Broken) == 0 {
			r.Dropped = append(r.Dropped, Dropped{fd.ID, fd.Title, "the rerun gave the output the intent requires, so it didn't reproduce"})
			continue
		}
		key := strings.Join(strings.Fields(strings.ToLower(fd.RootCause)), " ")
		if i, ok := group[key]; ok && key != "" {
			k := &r.Kept[i]
			k.IDs = append(k.IDs, fd.ID)
			if fd.Reviewer != "" && !has(k.Reviewers, fd.Reviewer) {
				k.Reviewers = append(k.Reviewers, fd.Reviewer)
			}
			k.Repros = append(k.Repros, *rep)
			if k.EARS == "" {
				k.EARS, k.PlanStep = fd.EARS, fd.PlanStep
			}
			r.Summary.Merged++
			continue
		}
		kind := fd.Kind
		if kind == "" {
			kind = KindBug
		}
		k := Kept{ID: fd.ID, IDs: []string{fd.ID}, Title: fd.Title, Kind: kind, RootCause: fd.RootCause,
			Repros: []Repro{*rep}, EARS: fd.EARS, PlanStep: fd.PlanStep}
		if fd.Reviewer != "" {
			k.Reviewers = []string{fd.Reviewer}
		}
		if key != "" {
			group[key] = len(r.Kept)
		}
		r.Kept = append(r.Kept, k)
	}
	r.Summary.Findings = len(f.Findings)
	r.Summary.Kept = len(r.Kept)
	r.Summary.Dropped = len(r.Dropped)
	r.Blocking = len(r.Kept) > 0
	return r
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// rerun runs a finding's command and says which parts of want it broke.
func rerun(fd Finding, o Options) (*Repro, error) {
	ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", fd.Command)
	cmd.Dir = o.Dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	switch {
	case ctx.Err() != nil:
		// A hang is a failure the rerun shows, so it is kept and blocks.
		return &Repro{Finding: fd.ID, Command: fd.Command, ExitCode: -1, Output: clip(out.String()),
			Broken: []string{fmt.Sprintf("the command didn't finish in %s", o.Timeout)}}, nil
	case errors.As(err, &ee):
		code = ee.ExitCode()
	case err != nil:
		return nil, fmt.Errorf("the command couldn't start: %v", err)
	}
	text := out.String()
	rep := &Repro{Finding: fd.ID, Command: fd.Command, ExitCode: code, Output: clip(text), Broken: []string{}}
	w := fd.Want
	if w.ExitCode != nil && code != *w.ExitCode {
		rep.Broken = append(rep.Broken, fmt.Sprintf("exit code %d, want %d", code, *w.ExitCode))
	}
	for _, s := range w.OutputContains {
		if !strings.Contains(text, s) {
			rep.Broken = append(rep.Broken, fmt.Sprintf("output lacks %q", s))
		}
	}
	for _, s := range w.OutputLacks {
		if strings.Contains(text, s) {
			rep.Broken = append(rep.Broken, fmt.Sprintf("output has %q", s))
		}
	}
	return rep, nil
}

func clip(s string) string {
	if len(s) <= maxOutput {
		return s
	}
	return s[:maxOutput] + "\n[... cut]"
}

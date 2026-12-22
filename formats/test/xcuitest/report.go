package xcuitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// report holds the results to the plan. A planned step with no result is
// never passed: the first in a scenario is errored, and those after a step
// that didn't pass are skipped.
func report(p *plan.Plan, res *results) *run.Report {
	r := &run.Report{Schema: run.Schema, Format: "xcuitest", Commit: res.Commit, // checked by the caller against the one to prove
		Plan: run.PlanRef{Title: p.Title, Ticket: p.Ticket, Hash: plan.Hash(p)}}
	for _, sc := range p.Scenarios {
		out := run.Scenario{ID: sc.ID, Title: sc.Title, Steps: []run.Step{}}
		if len(sc.Steps) > 0 {
			name := sc.Steps[0].App.Test
			t := res.Tests[name]
			out.Steps = steps(sc, name, t)
			if t != nil {
				out.DurationMs = t.Ms
				r.Recordings = append(r.Recordings, video(sc.ID, t)...)
				if len(t.Records) > 0 {
					began := time.UnixMilli(t.Records[0].AtMs).UTC()
					if r.StartedAt.IsZero() || began.Before(r.StartedAt) {
						r.StartedAt = began
					}
				}
			}
		}
		out.Status = run.ScenarioStatus(out.Steps)
		r.DurationMs += out.DurationMs
		r.Scenarios = append(r.Scenarios, out)
	}
	if r.StartedAt.IsZero() {
		r.StartedAt = time.Now().UTC()
	}
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	return r
}

func steps(sc plan.Scenario, name string, t *test) []run.Step {
	out := make([]run.Step, len(sc.Steps))
	stopped := false // a step before this one didn't pass
	taken := -1      // the last step the test took
	var why []string // the test's failures that no step has claimed
	if t != nil {
		why = slices.Clone(t.Failures)
	}
	for i, st := range sc.Steps {
		s := run.Step{ID: st.ID, Name: st.Name, Status: run.Skipped}
		var got []record
		if t != nil {
			got = recordsOf(t.Records, st.ID)
		}
		switch {
		case t == nil && !stopped:
			s.Status, s.Error = run.Errored, name+" has no result, so this step was not run"
		case t == nil:
		case len(got) > 0:
			judge(&s, st, t, got, why)
			if taken < 0 && s.Status == run.Errored && got[len(got)-1].Type == "skip" {
				s.Status = run.Skipped // the whole test was, before it did anything
			}
			taken = i
		case t.Result == "Skipped" && taken < 0:
			s.Error = name + " was skipped"
		case !stopped:
			s.Status, s.Error = run.Errored, notTaken(sc, name, t)
		}
		stopped = stopped || s.Status != run.Passed
		out[i] = s
	}
	// What no step claimed, such as a failure between steps, still shows, and
	// still fails the scenario.
	left := slices.DeleteFunc(why, func(m string) bool { return m == "" })
	if t == nil || len(out) == 0 || len(left) == 0 && (t.Result != "Failed" || stopped) {
		return out
	}
	s := &out[max(taken, 0)]
	if s.Status == run.Passed {
		s.Status = run.Failed
	}
	msg := name + " failed outside its steps"
	if len(left) > 0 {
		msg += ": " + strings.Join(left, "\n")
	}
	s.Error = strings.TrimSpace(s.Error + "\n" + msg)
	return out
}

func recordsOf(all []record, step string) []record {
	var out []record
	for _, r := range all {
		if r.Step == step {
			out = append(out, r)
		}
	}
	return out
}

// notTaken says why a test that ran has nothing for a step.
func notTaken(sc plan.Scenario, name string, t *test) string {
	msg := name + " never took this step"
	if t.Result == "Skipped" {
		msg = name + " was skipped before it took this step"
	}
	var others []string
	for _, r := range t.Records {
		if r.Type == "start" && !slices.Contains(others, r.Step) && !slices.ContainsFunc(sc.Steps, func(s plan.Step) bool { return s.ID == r.Step }) {
			others = append(others, r.Step)
		}
	}
	if len(others) > 0 {
		msg += fmt.Sprintf(", but took %s, which its scenario doesn't have", strings.Join(others, ", "))
	}
	return msg
}

// judge fills in a step the test took: its checks, pictures and failures.
// It empties the entries of why that are the step's.
func judge(s *run.Step, st plan.Step, t *test, got []record, why []string) {
	s.Status = run.Passed
	if t.Tries > 1 {
		s.Tries = t.Tries
	}
	seen := map[string]json.RawMessage{}
	ended, skipped := false, false
	before, failed := 0, 0
	var began int64
	for _, r := range got {
		if ended && r.Type != "start" {
			continue // seen after the step was over, so not what it proves
		}
		switch r.Type {
		case "start": // a step taken again is judged on its last go
			began, ended, skipped = r.AtMs, false, false
			before, failed = r.Failures, 0
			seen, s.Attachments, s.Error, s.DurationMs = map[string]json.RawMessage{}, nil, "", 0
		case "saw":
			seen[r.Check] = r.Value
		case "picture":
			for _, f := range t.Files {
				if strings.HasPrefix(f.Suggested, r.Picture) {
					s.Attachments = append(s.Attachments, run.Attachment{Name: "Screen", Path: at(f)})
				}
			}
		case "end", "skip":
			ended, skipped = true, r.Type == "skip"
			failed, s.Error = r.Failures, r.Error
		}
		if began > 0 {
			s.DurationMs = max(s.DurationMs, r.AtMs-began)
		}
	}
	if skipped {
		s.Status, s.Error = run.Errored, strings.TrimSpace("the test skipped itself here, so this step was not run. "+s.Error)
		return
	}
	for _, e := range st.Expect {
		v, ok := seen[e.Name]
		res := run.ExpectResult{Subject: e.Subject, Name: e.Name, Op: e.Op, Expected: e.Value, Status: run.Failed}
		if !ok {
			res.Message = fmt.Sprintf("the test never saw this; call see(%q, ...) in the step", e.Name)
			if !ended {
				res.Message = "the test stopped before it saw this"
			}
		} else if out := expect.Check(e.Op, e.Value, e.Not, decode(v)); true {
			res.Actual, res.Message = out.Actual, out.Message
			if out.Passed {
				res.Status = run.Passed
			}
		}
		if res.Status == run.Failed {
			s.Status = run.Failed
		}
		s.Expects = append(s.Expects, res)
	}
	// Xcode lists the failures in the order they happened, and the step says
	// how many came before it and how many are its own.
	to := before + failed
	if !ended {
		to = len(why)
	}
	var mine []string
	for i := before; i < min(to, len(why)); i++ {
		if why[i] != "" {
			mine, why[i] = append(mine, why[i]), ""
		}
	}
	if len(mine) == 0 && !ended {
		mine = []string{"the test stopped in this step"}
	} else if len(mine) == 0 && failed > 0 && s.Error == "" {
		mine = []string{"the test failed in this step"}
	}
	if len(mine) == 0 && s.Error == "" {
		return
	}
	s.Status = run.Failed
	for _, m := range mine {
		if e, ok := assertion(m); ok {
			s.Expects = append(s.Expects, e)
		} else if s.Error == "" {
			s.Error = m
		} else if !strings.Contains(s.Error, m) {
			s.Error += "\n" + m
		}
	}
	for _, f := range t.Files {
		if f.Failure && picture(f) && !slices.ContainsFunc(s.Attachments, func(a run.Attachment) bool { return a.Path == at(f) }) {
			s.Attachments = append(s.Attachments, run.Attachment{Name: "Screen when it failed", Path: at(f)})
		}
	}
}

func decode(b json.RawMessage) any {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

// reEqual is how Xcode words a broken XCTAssertEqual, such as
// `Send.swift:9: XCTAssertEqual failed: ("Sending") is not equal to ("Sent") - Status`.
var reEqual = regexp.MustCompile(`(?s)^(.*?)XCTAssertEqual failed: \("(.*)"\) is not equal to \("(.*)"\)(?: - (.*))?$`)

// assertion reads a broken XCTAssertEqual as a check: by custom the first
// value is what the app gave and the second what was wanted.
func assertion(m string) (run.ExpectResult, bool) {
	g := reEqual.FindStringSubmatch(m)
	if g == nil {
		return run.ExpectResult{}, false
	}
	name := g[4]
	if name == "" {
		name = strings.TrimSuffix(strings.TrimSpace(g[1]), ":")
	}
	quote := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	return run.ExpectResult{Subject: "shown", Name: name, Op: "equals", Actual: quote(g[2]), Expected: quote(g[3]), Status: run.Failed}, true
}

func picture(f file) bool {
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".png", ".jpg", ".jpeg", ".heic": // the exporter makes a HEIC a JPEG
		return true
	}
	return false
}

// video is the recording Xcode made of the test, when its test plan asks
// for one.
func video(scenario string, t *test) []run.Recording {
	for _, f := range t.Files {
		if strings.EqualFold(filepath.Ext(f.Name), ".mp4") {
			return []run.Recording{{Kind: run.RecordUI, Scenario: scenario, Format: "mp4", Path: at(f), Bytes: f.Bytes, DurationMs: t.Ms}}
		}
	}
	return nil
}

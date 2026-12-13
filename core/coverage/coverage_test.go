package coverage

import (
	"reflect"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
)

func fixture() (*spec.Doc, *plan.Plan) {
	s := &spec.Doc{Requirements: []spec.Requirement{
		{ID: "REQ-1", Text: "one"}, {ID: "REQ-2", Text: "two"}, {ID: "REQ-3", Text: "three"}, {ID: "REQ-4", Text: "four"},
	}}
	p := &plan.Plan{Scenarios: []plan.Scenario{
		{ID: "SC-1", Title: "Happy path", Covers: []string{"REQ-1"}, Steps: []plan.Step{
			{ID: "SC-1.1", Name: "Create"}, {ID: "SC-1.2", Name: "Wait", Covers: []string{"REQ-2"}},
		}},
		{ID: "SC-2", Title: "Bad input", Covers: []string{"REQ-9"}, Steps: []plan.Step{{ID: "SC-2.1", Name: "Reject", Covers: []string{"REQ-1"}}}},
		{ID: "SC-3", Title: "Not written yet", Covers: []string{"REQ-3"}},
	}}
	return s, p
}

func ids(reqs []Requirement) []string {
	var out []string
	for _, r := range reqs {
		out = append(out, r.ID)
	}
	return out
}

func TestBuildNoRun(t *testing.T) {
	s, p := fixture()
	c := Build(s, p, nil)
	// R3: gaps first. REQ-3 is only covered by a scenario with no steps.
	if got, want := ids(c.Requirements), []string{"REQ-3", "REQ-4", "REQ-1", "REQ-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if c.Complete {
		t.Error("coverage with gaps reads as complete")
	}
	if got := c.Requirements[2].By; len(got) != 2 || got[0].ID != "SC-1" || got[1].ID != "SC-2.1" {
		t.Errorf("REQ-1 covered by %v", got)
	}
	if c.Requirements[0].Result != "" {
		t.Error("result set with no run")
	}
	if len(c.EmptyScenarios) != 1 || c.EmptyScenarios[0].ID != "SC-3" {
		t.Errorf("empty scenarios = %v", c.EmptyScenarios)
	}
	// R4: unknown ids, with where they were found.
	if len(c.Unknown) != 1 || c.Unknown[0].ID != "REQ-9" || c.Unknown[0].In.ID != "SC-2" {
		t.Errorf("unknown = %v", c.Unknown)
	}
	want := []string{
		"REQ-3 is not covered by any scenario",
		"REQ-4 is not covered by any scenario",
		"SC-3 (Not written yet) has no steps",
		"SC-2 covers REQ-9, which isn't in the spec",
	}
	if got := c.Gaps; !reflect.DeepEqual(got, want) {
		t.Errorf("gaps = %q", got)
	}
	if s := c.Summary; s.Requirements != 4 || s.Covered != 2 {
		t.Errorf("summary = %+v", s)
	}
}

func TestBuildWithRun(t *testing.T) {
	s, p := fixture()
	r := &run.Report{Scenarios: []run.Scenario{
		{ID: "SC-1", Status: run.Failed, Steps: []run.Step{{ID: "SC-1.1", Status: run.Passed}, {ID: "SC-1.2", Status: run.Failed}}},
		{ID: "SC-2", Status: run.Passed, Steps: []run.Step{{ID: "SC-2.1", Status: run.Passed}}},
	}}
	c := Build(s, p, r)
	got := map[string]string{}
	for _, q := range c.Requirements {
		got[q.ID] = q.Result
	}
	// REQ-1: SC-1 failed (one of its steps did), even though SC-2.1 passed.
	want := map[string]string{"REQ-1": Failed, "REQ-2": Failed, "REQ-3": NotRun, "REQ-4": NotRun}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("results = %v, want %v", got, want)
	}

	r.Scenarios[0].Status, r.Scenarios[0].Steps[1].Status = run.Passed, run.Passed
	for _, q := range Build(s, p, r).Requirements {
		if q.Covered && q.Result != Passed {
			t.Errorf("%s = %s after everything passed", q.ID, q.Result)
		}
	}

	r.Scenarios[0].Status, r.Scenarios[0].Steps[1].Status = run.Failed, run.Skipped
	for _, q := range Build(s, p, r).Requirements {
		if q.ID == "REQ-2" && q.Result != NotRun {
			t.Errorf("REQ-2 covered by a skipped step = %s, want not_run", q.Result)
		}
	}
}

func TestComplete(t *testing.T) {
	s := &spec.Doc{Requirements: []spec.Requirement{{ID: "REQ-1"}}}
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Covers: []string{"REQ-1"}, Steps: []plan.Step{{ID: "SC-1.1"}}}}}
	c := Build(s, p, nil)
	if !c.Complete || len(c.Gaps) != 0 {
		t.Errorf("full coverage reads as gaps: %q", c.Gaps)
	}
	// R4: an id the spec doesn't have is a gap, likely a typo.
	p.Scenarios[0].Steps[0].Covers = []string{"REQ-11"}
	if c := Build(s, p, nil); c.Complete || len(c.Unknown) != 1 {
		t.Errorf("unknown id: complete %v, unknown %v", c.Complete, c.Unknown)
	}
}

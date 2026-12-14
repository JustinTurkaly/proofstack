package coverage

import (
	"errors"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/features"
	"github.com/JustinTurkaly/proofstack/core/plan"
)

func TestBuildFeatures(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{
		{ID: "SC-1", Covers: []string{"REQ-1"}, Steps: []plan.Step{{ID: "SC-1.1", Covers: []string{"REQ-2"}}}},
		{ID: "SC-2", Covers: []string{"REQ-3"}}, // no steps, tests nothing
	}}
	m := &features.Map{Dir: "features", Features: []features.Feature{
		{File: "ok.md", Title: "Ok", Requirements: []string{"REQ-1", "REQ-2"}, Plans: []string{"a"}},
		{File: "none.md", Title: "None"},
		{File: "partial.md", Title: "Partial", Requirements: []string{"REQ-1", "REQ-3"}, Plans: []string{"a", "b"}},
	}, Issues: []features.Issue{{File: "x.md", Message: "isn't listed in README.md"}}}
	r := BuildFeatures(m, map[string]PlanSource{"a": {Plan: p}, "b": {Err: errors.New("nope")}})
	if r.Summary != (FeatureSummary{Features: 3, Covered: 1}) || r.Complete {
		t.Fatalf("summary = %+v complete=%v", r.Summary, r.Complete)
	}
	if r.Features[0].File != "none.md" || r.Features[2].File != "ok.md" {
		t.Errorf("order = %v %v %v", r.Features[0].File, r.Features[1].File, r.Features[2].File)
	}
	if by := r.Features[2].Requirements[1].By; len(by) != 1 || by[0] != "a#SC-1.1" {
		t.Errorf("by = %v", by)
	}
	want := []string{
		"None (none.md) names no requirement",
		"None (none.md) names no plan",
		"Partial (partial.md): plan b can't be read: nope",
		"Partial (partial.md): no scenario in its plans covers REQ-3",
		"x.md: isn't listed in README.md",
	}
	if strings.Join(r.Gaps, "\n") != strings.Join(want, "\n") {
		t.Errorf("gaps:\n%s", strings.Join(r.Gaps, "\n"))
	}
}

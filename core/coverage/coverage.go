// Package coverage answers a reviewer's question: is every requirement
// tested, and did those tests pass? It joins Spec IR, Plan IR and,
// optionally, Run IR by the requirement ids that scenarios and steps cover.
package coverage

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
)

// Results a requirement can have once a run is known.
const (
	Passed = "passed"
	Failed = "failed"
	NotRun = "not_run"
)

// Report is the coverage of one spec by one plan.
type Report struct {
	Requirements   []Requirement `json:"requirements"`              // gaps first, then spec order
	EmptyScenarios []Ref         `json:"empty_scenarios,omitempty"` // scenarios with no steps
	Unknown        []Unknown     `json:"unknown,omitempty"`         // covered ids the spec doesn't have
	Summary        Summary       `json:"summary"`
	HasRun         bool          `json:"has_run"`
}

// Requirement is one requirement and what tests it.
type Requirement struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Covered bool   `json:"covered"`
	By      []Ref  `json:"covered_by,omitempty"`
	Result  string `json:"result,omitempty"` // passed, failed or not_run; empty with no run
}

// Ref names a scenario or a step.
type Ref struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Unknown is a covered id that isn't in the spec, and where it was found.
type Unknown struct {
	ID string `json:"id"`
	In Ref    `json:"in"`
}

// Summary counts requirements.
type Summary struct {
	Requirements int `json:"requirements"`
	Covered      int `json:"covered"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	NotRun       int `json:"not_run"`
}

// Complete reports whether every requirement is covered and every scenario
// has steps.
func (r *Report) Complete() bool {
	return r.Summary.Covered == r.Summary.Requirements && len(r.EmptyScenarios) == 0
}

// Gaps says, one line each, what is missing: uncovered requirements, empty
// scenarios and unknown ids.
func (r *Report) Gaps() []string {
	var out []string
	for _, q := range r.Requirements {
		if !q.Covered {
			out = append(out, q.ID+" is not covered by any scenario")
		}
	}
	for _, s := range r.EmptyScenarios {
		out = append(out, fmt.Sprintf("%s (%s) has no steps", s.ID, s.Title))
	}
	for _, u := range r.Unknown {
		out = append(out, fmt.Sprintf("%s covers %s, which isn't in the spec", u.In.ID, u.ID))
	}
	return out
}

// Build works out coverage. r may be nil when there is no run.
func Build(s *spec.Doc, p *plan.Plan, r *run.Report) *Report {
	rep := &Report{HasRun: r != nil}
	known := map[string]bool{}
	for _, q := range s.Requirements {
		known[q.ID] = true
	}
	by := map[string][]Ref{}
	note := func(ids []string, at Ref) {
		for _, id := range ids {
			if known[id] {
				by[id] = append(by[id], at)
			} else {
				rep.Unknown = append(rep.Unknown, Unknown{ID: id, In: at})
			}
		}
	}
	for _, sc := range p.Scenarios {
		ref := Ref{ID: sc.ID, Title: sc.Title}
		if len(sc.Steps) == 0 {
			// A scenario with no steps tests nothing, so it covers nothing.
			rep.EmptyScenarios = append(rep.EmptyScenarios, ref)
			for _, id := range sc.Covers {
				if !known[id] {
					rep.Unknown = append(rep.Unknown, Unknown{ID: id, In: ref})
				}
			}
			continue
		}
		note(sc.Covers, ref)
		for _, st := range sc.Steps {
			note(st.Covers, Ref{ID: st.ID, Title: st.Name})
		}
	}
	results := runResults(r)
	var gaps, rest []Requirement
	for _, q := range s.Requirements {
		req := Requirement{ID: q.ID, Text: q.Text, By: by[q.ID], Covered: len(by[q.ID]) > 0}
		if r != nil {
			req.Result = result(req.By, results)
		}
		rep.Summary.Requirements++
		if req.Covered {
			rep.Summary.Covered++
			rest = append(rest, req)
		} else {
			gaps = append(gaps, req)
		}
		switch req.Result {
		case Passed:
			rep.Summary.Passed++
		case Failed:
			rep.Summary.Failed++
		case NotRun:
			rep.Summary.NotRun++
		}
	}
	rep.Requirements = append(gaps, rest...)
	return rep
}

// runResults maps every scenario and step id in a run to its status.
func runResults(r *run.Report) map[string]string {
	out := map[string]string{}
	if r == nil {
		return out
	}
	for _, sc := range r.Scenarios {
		out[sc.ID] = sc.Status
		for _, st := range sc.Steps {
			out[st.ID] = st.Status
		}
	}
	return out
}

// result is failed if anything covering the requirement failed or errored,
// passed if everything covering it passed, and not_run otherwise.
func result(by []Ref, results map[string]string) string {
	if len(by) == 0 {
		return NotRun
	}
	all := true
	for _, ref := range by {
		switch results[ref.ID] {
		case run.Failed, run.Errored:
			return Failed
		case run.Passed:
		default:
			all = false
		}
	}
	if all {
		return Passed
	}
	return NotRun
}

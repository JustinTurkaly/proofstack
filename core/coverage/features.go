package coverage

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/core/features"
	"github.com/JustinTurkaly/proofstack/core/plan"
)

// FeatureReport is the coverage of a feature map: which user-facing features
// have requirements and plans that test them.
type FeatureReport struct {
	Dir      string           `json:"dir"`
	Features []Feature        `json:"features"` // gaps first, then map order
	Issues   []features.Issue `json:"issues,omitempty"`
	Summary  FeatureSummary   `json:"summary"`
	// Complete is true when every feature is covered and the map has no
	// issues.
	Complete bool     `json:"complete"`
	Gaps     []string `json:"gaps,omitempty"`
}

// FeatureSummary counts features.
type FeatureSummary struct {
	Features int `json:"features"`
	Covered  int `json:"covered"`
}

// Feature is one feature and what covers it.
type Feature struct {
	File         string               `json:"file"`
	Title        string               `json:"title"`
	Requirements []FeatureRequirement `json:"requirements,omitempty"`
	Plans        []string             `json:"plans,omitempty"`
	// Covered is true when the feature names at least one requirement and
	// one plan, every plan can be read, and its plans test every requirement.
	Covered bool     `json:"covered"`
	Gaps    []string `json:"gaps,omitempty"`
}

// FeatureRequirement is a requirement a feature names, and the scenarios or
// steps in the feature's plans that cover it.
type FeatureRequirement struct {
	ID string   `json:"id"`
	By []string `json:"covered_by,omitempty"` // PLAN#ID
}

// PlanSource is a plan a feature names, read, or why it couldn't be.
type PlanSource struct {
	Plan *plan.Plan
	Err  error
}

// BuildFeatures works out a feature map's coverage. plans holds each plan
// path the map names, as the caller read it.
func BuildFeatures(m *features.Map, plans map[string]PlanSource) *FeatureReport {
	rep := &FeatureReport{Dir: m.Dir, Issues: m.Issues}
	var gaps, rest []Feature
	for _, f := range m.Features {
		fc := Feature{File: f.File, Title: f.Title, Plans: f.Plans}
		name := fmt.Sprintf("%s (%s)", f.Title, f.File)
		if len(f.Requirements) == 0 {
			fc.Gaps = append(fc.Gaps, name+" names no requirement")
		}
		if len(f.Plans) == 0 {
			fc.Gaps = append(fc.Gaps, name+" names no plan")
		}
		by := map[string][]string{}
		for _, path := range f.Plans {
			src := plans[path]
			if src.Err != nil || src.Plan == nil {
				msg := "can't be read"
				if src.Err != nil {
					msg += ": " + src.Err.Error()
				}
				fc.Gaps = append(fc.Gaps, fmt.Sprintf("%s: plan %s %s", name, path, msg))
				continue
			}
			for _, sc := range src.Plan.Scenarios {
				if len(sc.Steps) == 0 {
					continue
				}
				for _, id := range sc.Covers {
					by[id] = append(by[id], path+"#"+sc.ID)
				}
				for _, st := range sc.Steps {
					for _, id := range st.Covers {
						by[id] = append(by[id], path+"#"+st.ID)
					}
				}
			}
		}
		for _, id := range f.Requirements {
			fc.Requirements = append(fc.Requirements, FeatureRequirement{ID: id, By: by[id]})
			if len(by[id]) == 0 && len(f.Plans) > 0 {
				fc.Gaps = append(fc.Gaps, fmt.Sprintf("%s: no scenario in its plans covers %s", name, id))
			}
		}
		fc.Covered = len(fc.Gaps) == 0
		rep.Summary.Features++
		if fc.Covered {
			rep.Summary.Covered++
			rest = append(rest, fc)
		} else {
			gaps = append(gaps, fc)
			rep.Gaps = append(rep.Gaps, fc.Gaps...)
		}
	}
	rep.Features = append(gaps, rest...)
	for _, i := range m.Issues {
		rep.Gaps = append(rep.Gaps, i.String())
	}
	rep.Complete = len(rep.Gaps) == 0
	return rep
}

// Package record makes walkthroughs of a run: a recording a reviewer can
// watch instead of reading the evidence page step by step.
//
// A walkthrough is built in three parts. A storyboard (this file) says what
// to show and for how long, from the Run IR and the plan. A player, the
// Playwright adapter's `record` command, opens a page in Chromium and takes
// a screenshot for each frame. The encoder turns the screenshots into a
// GIF, an MP4 or a folder of PNGs. Only the storyboard knows Proofstack;
// the player just follows it.
package record

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/render"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Action is one thing the player does. Do is one of:
//
//	top     scroll to the top of the page
//	scroll  scroll Target (an element id) to the middle of the window,
//	        taking Frames screenshots on the way, MS each
//	open    open Target (a <details> element) and mark it as the focus
//	hold    take one screenshot shown for MS
//
// Caption, when set, is shown in a bar at the bottom of the window from
// then on.
type Action struct {
	Do      string `json:"do"`
	Target  string `json:"target,omitempty"`
	Frames  int    `json:"frames,omitempty"`
	MS      int    `json:"ms,omitempty"`
	Caption string `json:"caption,omitempty"`
}

// How long things stay on screen, in milliseconds.
const (
	holdIntro    = 2400 // the page's header and verdict
	holdKey      = 2600 // a key step, opened
	holdFailed   = 4000 // a failed step, opened, with expected and got
	holdRoutine  = 450  // a step scrolled past
	holdScenario = 900  // a scenario's heading
	holdOutro    = 2000 // back at the top
	scrollFrames = 4    // frames per scroll, for motion
	scrollMS     = 80
)

// Walkthrough is the storyboard for the evidence page of r: the header, then
// each scenario in order. Key steps are opened and held long enough to
// read; the rest are scrolled past. A step is key when the plan marks it or
// its scenario critical, or when it failed. When the plan marks nothing
// critical, each scenario's first step is key too.
func Walkthrough(r *run.Report, p *plan.Plan) []Action {
	critical, marked := criticalSteps(p)
	acts := []Action{
		{Do: "top"},
		{Do: "hold", MS: holdIntro, Caption: intro(r)},
	}
	for _, sc := range r.Scenarios {
		acts = append(acts,
			Action{Do: "scroll", Target: render.ScenarioAnchor(sc.ID), Frames: scrollFrames, MS: scrollMS, Caption: sc.Title},
			Action{Do: "hold", MS: holdScenario},
		)
		for i, st := range sc.Steps {
			caption := fmt.Sprintf("%s · %s · %s", st.ID, st.Name, st.Status)
			bad := st.Status == run.Failed || st.Status == run.Errored
			key := bad || critical[st.ID] || (!marked && i == 0 && st.Status != run.Skipped)
			if !key {
				acts = append(acts, Action{Do: "scroll", Target: st.ID, Frames: 2, MS: scrollMS, Caption: caption},
					Action{Do: "hold", MS: holdRoutine})
				continue
			}
			hold := holdKey
			if bad {
				hold = holdFailed
			}
			acts = append(acts,
				Action{Do: "open", Target: st.ID},
				Action{Do: "scroll", Target: st.ID, Frames: scrollFrames, MS: scrollMS, Caption: caption},
				Action{Do: "hold", MS: hold},
			)
		}
	}
	return append(acts,
		Action{Do: "top"},
		Action{Do: "hold", MS: holdOutro, Caption: intro(r)},
	)
}

// criticalSteps lists the steps the plan marks critical, directly or
// through their scenario, and says whether the plan marks anything.
func criticalSteps(p *plan.Plan) (map[string]bool, bool) {
	out := map[string]bool{}
	if p == nil {
		return out, false
	}
	marked := false
	for _, sc := range p.Scenarios {
		marked = marked || sc.Critical
		for _, st := range sc.Steps {
			if sc.Critical || st.Critical {
				out[st.ID] = true
				marked = true
			}
		}
	}
	return out, marked
}

func intro(r *run.Report) string {
	s := r.Plan.Title
	if r.Plan.Ticket != "" {
		s = r.Plan.Ticket + " · " + s
	}
	n := r.Summary.Passed + r.Summary.Failed + r.Summary.Skipped + r.Summary.Errored
	switch bad := r.Summary.Failed + r.Summary.Errored; {
	case bad > 0:
		return fmt.Sprintf("%s · %d of %d steps failed", s, bad, n)
	case r.Summary.Skipped > 0:
		return fmt.Sprintf("%s · %d of %d steps passed", s, r.Summary.Passed, n)
	}
	return fmt.Sprintf("%s · all %d steps passed", s, n)
}

// Duration is how long a storyboard plays, in milliseconds.
func Duration(acts []Action) int64 {
	var ms int64
	for _, a := range acts {
		switch a.Do {
		case "scroll":
			ms += int64(a.Frames * a.MS)
		case "hold":
			ms += int64(a.MS)
		}
	}
	return ms
}

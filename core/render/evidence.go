package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

//go:embed templates/evidence.html
var evidencePage string

var evidenceTmpl = template.Must(template.New("evidence").Funcs(template.FuncMap{
	"sym": func(status string) string {
		switch status {
		case run.Passed:
			return "✓"
		case run.Failed, run.Errored:
			return "✕"
		}
		return "–"
	},
}).Parse(evidencePage))

// EvidencePage renders a run as one self-contained HTML page: no scripts, no
// fonts or files from elsewhere. p is optional; with it, steps also show the
// request they sent. gaps, if any, are listed at the top: requirements the
// plan doesn't cover.
func EvidencePage(r *run.Report, p *plan.Plan, gaps []string) ([]byte, error) {
	v := evidenceModel(r, p)
	v.Gaps = gaps
	var buf bytes.Buffer
	if err := evidenceTmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type evView struct {
	Title, Ticket, Format, Commit, When, Duration string
	Status                                        string
	Verdict                                       string
	Passed, Failed, Skipped, Errored, Total       int
	Gaps                                          []string // coverage gaps against the spec
	Failures                                      []evFailure
	Scenarios                                     []evScenario
}

type evFailure struct {
	ID, Name, Scenario, Why string
}

type evScenario struct {
	Title, Status, Duration string
	Passed, Total           int
	Steps                   []evStep
}

type evStep struct {
	ID, Name, Status, Duration string
	Method, URL                string
	Tries                      int
	StoppedBy, StoppedByName   string // for a skipped step: the step that stopped it
	Checks                     []evCheck
	Captures                   []run.Captured
	Response                   *run.Response // body pretty-printed
	Error                      string
	Open                       bool
}

type evCheck struct {
	What, Expected, Got, Status, Message string
}

func evidenceModel(r *run.Report, p *plan.Plan) evView {
	v := evView{
		Title: r.Plan.Title, Ticket: r.Plan.Ticket, Format: r.Format, Commit: short(r.Commit),
		When: r.StartedAt.UTC().Format("Jan 2, 2006 at 15:04 UTC"), Duration: dur(r.DurationMs), Status: r.Status,
		Passed: r.Summary.Passed, Failed: r.Summary.Failed, Skipped: r.Summary.Skipped, Errored: r.Summary.Errored,
	}
	if v.Title == "" && p != nil {
		v.Title = p.Title
	}
	if v.Title == "" {
		v.Title = "Test run"
	}
	v.Total = v.Passed + v.Failed + v.Errored + v.Skipped
	v.Verdict = verdict(v)
	steps := map[string]plan.Step{}
	if p != nil {
		for _, sc := range p.Scenarios {
			for _, st := range sc.Steps {
				steps[st.ID] = st
			}
		}
	}
	for _, sc := range r.Scenarios {
		es := evScenario{Title: sc.Title, Status: sc.Status, Duration: dur(sc.DurationMs), Total: len(sc.Steps)}
		var stoppedBy, stoppedByName string // the last step in this scenario that failed
		for _, st := range sc.Steps {
			s := evStep{ID: st.ID, Name: st.Name, Status: st.Status, Duration: dur(st.DurationMs), Tries: st.Tries, Error: st.Error}
			if s.Name == "" {
				s.Name = st.ID // never an empty, unclickable link
			}
			if ps, ok := steps[st.ID]; ok && ps.Request != nil {
				s.Method, s.URL = ps.Request.Method, ps.Request.URL
			}
			switch st.Status {
			case run.Passed:
				es.Passed++
			case run.Skipped:
				s.StoppedBy, s.StoppedByName = stoppedBy, stoppedByName
			case run.Failed, run.Errored:
				s.Open = true
				stoppedBy, stoppedByName = s.ID, s.Name
				v.Failures = append(v.Failures, evFailure{ID: st.ID, Name: s.Name, Scenario: sc.Title, Why: why(st)})
			}
			for _, e := range st.Expects {
				s.Checks = append(s.Checks, evCheck{What: checkName(e), Expected: value(e.Expected), Got: value(e.Actual), Status: e.Status, Message: e.Message})
			}
			for _, c := range st.Captures {
				if c.Masked {
					c.Value = run.Masked // never show a masked value, whatever the file holds
				}
				s.Captures = append(s.Captures, c)
			}
			if st.Response != nil {
				resp := *st.Response
				resp.Body = prettyBody(resp.Body)
				s.Response = &resp
			}
			es.Steps = append(es.Steps, s)
		}
		v.Scenarios = append(v.Scenarios, es)
	}
	return v
}

// verdict sums up a run in one line: what passed, failed and was skipped.
func verdict(v evView) string {
	bad := v.Failed + v.Errored
	switch {
	case v.Total == 0 || v.Skipped == v.Total:
		return "No steps ran"
	case bad == 0 && v.Skipped == 0:
		return fmt.Sprintf("All %s passed", plural(v.Total, "step"))
	case bad == 0:
		return fmt.Sprintf("%d of %s passed, %d skipped", v.Passed, plural(v.Total, "step"), v.Skipped)
	}
	return fmt.Sprintf("%d of %s failed", bad, plural(v.Total, "step"))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// why says in one line what went wrong with a step.
func why(st run.Step) string {
	for _, e := range st.Expects {
		if e.Status == run.Failed || e.Status == run.Errored {
			got := value(e.Actual)
			if got == "" {
				got = "nothing"
			}
			want := value(e.Expected)
			if want == "" {
				want = "a value"
			}
			return fmt.Sprintf("%s: expected %s, got %s", checkName(e), want, got)
		}
	}
	if st.Error != "" {
		line, _, _ := strings.Cut(strings.TrimSpace(st.Error), "\n")
		return line
	}
	return st.Status
}

// checkName says what a check looked at, in plain words.
func checkName(e run.ExpectResult) string {
	var s string
	switch e.Subject {
	case "status":
		s = "Status"
	case "header":
		s = "Header " + e.Name
	case "json":
		s = e.Path
	case "text":
		s = "Body"
	case "duration":
		s = "Duration"
	default:
		s = e.Subject
		if e.Path != "" {
			s += " " + e.Path
		}
	}
	switch e.Op {
	case "", "equals":
	case "exists":
		s += " exists"
	default:
		s += " " + strings.ReplaceAll(e.Op, "_", " ")
	}
	return s
}

func value(b json.RawMessage) string {
	if len(b) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(b, &s) == nil && strings.HasPrefix(strings.TrimSpace(string(b)), `"`) {
		return `"` + s + `"`
	}
	return string(b)
}

func prettyBody(body string) string {
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(body), "", "  ") != nil {
		return body
	}
	return buf.String()
}

func dur(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return (time.Duration(ms) * time.Millisecond).String()
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

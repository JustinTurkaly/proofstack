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
	"add": func(a, b int) int { return a + b },
	"sym": func(status string) string {
		switch status {
		case run.Passed:
			return "✓"
		case run.Failed, run.Errored:
			return "✕"
		}
		return "–"
	},
	"stepName": func(v evView, id string) string {
		for _, sc := range v.Scenarios {
			for _, st := range sc.Steps {
				if st.ID == id {
					return st.Name
				}
			}
		}
		return id
	},
}).Parse(evidencePage))

// Masked is what the page shows in place of a hidden value.
const Masked = "••••"

// EvidencePage renders a run as one self-contained HTML page: no scripts, no
// fonts or files from elsewhere. p is optional; with it, steps also show the
// request they sent.
func EvidencePage(r *run.Report, p *plan.Plan) ([]byte, error) {
	var buf bytes.Buffer
	if err := evidenceTmpl.Execute(&buf, evidenceModel(r, p)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type evView struct {
	Title, Ticket, Format, Target, Commit, When, Duration string
	Status                                                string
	Passed, Failed, Skipped, Errored, Total               int
	Failures                                              []evFailure
	Scenarios                                             []evScenario
}

type evFailure struct {
	ID, Name, Scenario, Status, Why string
}

type evScenario struct {
	ID, Title, Status, Duration string
	Passed, Total               int
	Steps                       []evStep
}

type evStep struct {
	ID, Name, Status, Duration string
	Method, URL                string
	Tries                      int
	StoppedBy                  string // for a skipped step: the step that stopped it
	Checks                     []evCheck
	Captures                   []evCapture
	Response                   *evResponse
	Error                      string
	Open                       bool
}

type evCheck struct {
	What, Expected, Got, Status, Message string
}

type evCapture struct {
	Name, Value string
	Hidden      bool
}

type evResponse struct {
	Status    int
	Headers   []run.Pair
	Body      string
	Truncated bool
}

func evidenceModel(r *run.Report, p *plan.Plan) evView {
	v := evView{
		Title: r.Plan.Title, Ticket: r.Plan.Ticket, Format: r.Format, Target: r.Target, Commit: short(r.Commit),
		When: r.StartedAt.UTC().Format("Jan 2, 2006 at 15:04 UTC"), Duration: dur(r.DurationMs), Status: r.Status,
		Passed: r.Summary.Passed, Failed: r.Summary.Failed, Skipped: r.Summary.Skipped, Errored: r.Summary.Errored,
	}
	if v.Title == "" && p != nil {
		v.Title = p.Title
	}
	if v.Title == "" {
		v.Title = "Test run"
	}
	v.Total = v.Passed + v.Failed + v.Skipped + v.Errored
	steps := map[string]plan.Step{}
	if p != nil {
		for _, sc := range p.Scenarios {
			for _, st := range sc.Steps {
				steps[st.ID] = st
			}
		}
	}
	for _, sc := range r.Scenarios {
		es := evScenario{ID: sc.ID, Title: sc.Title, Status: sc.Status, Duration: dur(sc.DurationMs), Total: len(sc.Steps)}
		lastBad := ""
		for _, st := range sc.Steps {
			s := evStep{ID: st.ID, Name: st.Name, Status: st.Status, Duration: dur(st.DurationMs), Tries: st.Tries, Error: st.Error}
			if ps, ok := steps[st.ID]; ok && ps.Request != nil {
				s.Method, s.URL = ps.Request.Method, ps.Request.URL
			}
			switch st.Status {
			case run.Passed:
				es.Passed++
			case run.Skipped:
				s.StoppedBy = lastBad
			case run.Failed, run.Errored:
				lastBad = st.ID
				s.Open = true
				v.Failures = append(v.Failures, evFailure{ID: st.ID, Name: st.Name, Scenario: sc.Title, Status: st.Status, Why: why(st)})
			}
			for _, e := range st.Expects {
				s.Checks = append(s.Checks, evCheck{What: checkName(e), Expected: value(e.Expected), Got: value(e.Actual), Status: e.Status, Message: e.Message})
			}
			for _, c := range st.Captures {
				ec := evCapture{Name: c.Name, Value: c.Value, Hidden: c.Masked}
				if c.Masked {
					ec.Value = Masked // never show a masked value, whatever the file holds
				}
				s.Captures = append(s.Captures, ec)
			}
			if st.Response != nil {
				s.Response = &evResponse{Status: st.Response.Status, Headers: st.Response.Headers, Body: prettyBody(st.Response.Body), Truncated: st.Response.Truncated}
			}
			es.Steps = append(es.Steps, s)
		}
		v.Scenarios = append(v.Scenarios, es)
	}
	return v
}

// why says in one line what went wrong with a step.
func why(st run.Step) string {
	for _, e := range st.Expects {
		if e.Status == run.Failed || e.Status == run.Errored {
			got := value(e.Actual)
			if got == "" {
				got = "nothing"
			}
			return fmt.Sprintf("%s: expected %s, got %s", checkName(e), orEmpty(value(e.Expected)), got)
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

func orEmpty(s string) string {
	if s == "" {
		return "a value"
	}
	return s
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
	return (time.Duration(ms) * time.Millisecond).Round(time.Millisecond).String()
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func failingRun() *run.Report {
	return &run.Report{
		Schema: run.Schema, Plan: run.PlanRef{Title: "Sync <campaigns>", Ticket: "DEMO-142"}, Format: "hurl",
		StartedAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC), Status: run.Failed,
		Summary: run.Summary{Passed: 1, Failed: 2, Skipped: 1},
		Scenarios: []run.Scenario{
			{ID: "SC-1", Title: "Happy path", Status: run.Failed, Steps: []run.Step{
				{ID: "SC-1.1", Name: "Create a job", Status: run.Passed,
					Captures: []run.Captured{{Name: "session_token", Value: "s3cr3t-value", Masked: true}, {Name: "job_id", Value: "job_7"}}},
				{ID: "SC-1.2", Name: "Wait for the job", Status: run.Failed,
					Expects:  []run.ExpectResult{{Subject: "json", Path: "$.state", Op: "equals", Expected: json.RawMessage(`"DONE"`), Actual: json.RawMessage(`"COMPLETED"`), Status: run.Failed}},
					Response: &run.Response{Status: 200, Body: `{"state":"COMPLETED","b":1}`}},
				{ID: "SC-1.3", Name: "Check the partner", Status: run.Skipped},
			}},
			{ID: "SC-2", Title: "Bad budget", Status: run.Failed, Steps: []run.Step{
				{ID: "SC-2.1", Name: "Reject a zero budget", Status: run.Failed,
					Expects: []run.ExpectResult{{Subject: "status", Op: "equals", Expected: json.RawMessage(`422`), Actual: json.RawMessage(`200`), Status: run.Failed}}},
			}},
		},
	}
}

func TestEvidencePage(t *testing.T) {
	out, err := EvidencePage(failingRun(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		`<a href="#SC-1.2">Wait for the job</a>`, // R4: failures listed with links
		`<a href="#SC-2.1">Reject a zero budget</a>`,
		`id="SC-1.2" open`,                     // failed steps start open
		`expected <code>&#34;DONE&#34;</code>`, // R2
		`Got <code>&#34;COMPLETED&#34;</code>`,
		`skipped: Wait for the job failed first`, // R3
		`Sync &lt;campaigns&gt;`,                 // escaped
		`session_token = ••••`,                   // R5
		`job_id = job_7`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(s, "s3cr3t-value") {
		t.Error("page shows a masked value")
	}
	if !strings.Contains(s, "2 of 4 steps failed") {
		t.Error("verdict line is wrong")
	}
	if i, j := strings.Index(s, `href="#SC-1.2"`), strings.Index(s, `href="#SC-2.1"`); i < 0 || j < i {
		t.Error("failures are not in run order")
	}
	if strings.Contains(s, "<script") || strings.Contains(s, "https://") {
		t.Error("page is not self-contained")
	}
	if !strings.Contains(s, "&#34;state&#34;: &#34;COMPLETED&#34;,\n  &#34;b&#34;: 1") {
		t.Error("response body is not pretty-printed in its own key order")
	}
	again, _ := EvidencePage(failingRun(), nil, nil)
	if !bytes.Equal(out, again) {
		t.Error("same run gave a different page")
	}
}

func TestEvidencePagePassing(t *testing.T) {
	r := &run.Report{Schema: run.Schema, Plan: run.PlanRef{Title: "x"}, Status: run.Passed, Summary: run.Summary{Passed: 1},
		Scenarios: []run.Scenario{{ID: "SC-1", Title: "One", Status: run.Passed, Steps: []run.Step{{ID: "SC-1.1", Name: "a", Status: run.Passed}}}}}
	out, err := EvidencePage(r, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "All 1 step passed") || strings.Contains(s, `class="fails"`) {
		t.Error("passing page should say all passed and list no failures")
	}
}

func TestEvidencePageNothingRan(t *testing.T) {
	r := &run.Report{Schema: run.Schema, Status: run.Skipped, Summary: run.Summary{Skipped: 2},
		Scenarios: []run.Scenario{{ID: "SC-1", Title: "Happy path", Status: run.Skipped, Steps: []run.Step{
			{ID: "SC-1.1", Status: run.Skipped}, {ID: "SC-1.2", Status: run.Skipped},
		}}}}
	out, err := EvidencePage(r, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); !strings.Contains(s, "No steps ran") || strings.Contains(s, "steps failed") {
		t.Error("a run where nothing ran needs its own verdict")
	}
}

func TestEvidencePageUnnamedStep(t *testing.T) {
	r := failingRun()
	r.Scenarios[0].Steps[1].Name = ""
	out, err := EvidencePage(r, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`<a href="#SC-1.2">SC-1.2</a>`, `skipped: SC-1.2 failed first`} {
		if !strings.Contains(s, want) {
			t.Errorf("an unnamed step should show its ID: page lacks %q", want)
		}
	}
}

func TestVerdict(t *testing.T) {
	for _, c := range []struct {
		v    evView
		want string
	}{
		{evView{Passed: 7, Total: 7}, "All 7 steps passed"},
		{evView{Passed: 1, Total: 1}, "All 1 step passed"},
		{evView{Passed: 3, Skipped: 2, Total: 5}, "3 of 5 steps passed, 2 skipped"},
		{evView{Passed: 5, Failed: 1, Skipped: 1, Total: 7}, "1 of 7 steps failed"},
		{evView{Failed: 1, Errored: 2, Total: 3}, "3 of 3 steps failed"},
		{evView{Skipped: 2, Total: 2}, "No steps ran"},
		{evView{}, "No steps ran"},
	} {
		if got := verdict(c.v); got != c.want {
			t.Errorf("verdict(%+v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestEvidencePageGaps(t *testing.T) {
	out, err := EvidencePage(failingRun(), nil, []string{"REQ-4 <is> not covered by any scenario"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	gap := strings.Index(s, "REQ-4 &lt;is&gt; not covered")
	if gap < 0 || gap > strings.Index(s, `aria-label="Failures"`) {
		t.Error("coverage gaps should be listed, escaped, above the failures")
	}
	if clean, _ := EvidencePage(failingRun(), nil, nil); strings.Contains(string(clean), "Coverage gaps") {
		t.Error("a page with no gaps shows the gaps box")
	}
}

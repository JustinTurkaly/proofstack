package render

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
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
	out, err := EvidencePage(failingRun(), nil, nil, "")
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
	if !strings.Contains(s, `<span class="jk">&#34;state&#34;</span>: <span class="js">&#34;COMPLETED&#34;</span>,</div><div class="jl"><span class="jk">&#34;b&#34;</span>: <span class="jnum">1</span>`) {
		t.Error("response body is not highlighted JSON in its own key order")
	}
	again, _ := EvidencePage(failingRun(), nil, nil, "")
	if !bytes.Equal(out, again) {
		t.Error("same run gave a different page")
	}
}

func TestEvidencePagePassing(t *testing.T) {
	r := &run.Report{Schema: run.Schema, Plan: run.PlanRef{Title: "x"}, Status: run.Passed, Summary: run.Summary{Passed: 1},
		Scenarios: []run.Scenario{{ID: "SC-1", Title: "One", Status: run.Passed, Steps: []run.Step{{ID: "SC-1.1", Name: "a", Status: run.Passed}}}}}
	out, err := EvidencePage(r, nil, nil, "")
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
	out, err := EvidencePage(r, nil, nil, "")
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
	out, err := EvidencePage(r, nil, nil, "")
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
	out, err := EvidencePage(failingRun(), nil, []string{"REQ-4 <is> not covered by any scenario"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	gap := strings.Index(s, "REQ-4 &lt;is&gt; not covered")
	if gap < 0 || gap > strings.Index(s, `aria-label="Failures"`) {
		t.Error("coverage gaps should be listed, escaped, above the failures")
	}
	if clean, _ := EvidencePage(failingRun(), nil, nil, ""); strings.Contains(string(clean), "Coverage gaps") {
		t.Error("a page with no gaps shows the gaps box")
	}
}

func TestEvidenceBrowserSteps(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00")
	if err := os.MkdirAll(filepath.Join(dir, "shots"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shots", "f.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.png")); err != nil {
		t.Fatal(err)
	}
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "UI-1", Steps: []plan.Step{
		{ID: "UI-1.1", Kind: "ui", UI: &plan.UI{Action: "click", Target: &plan.UITarget{Role: "button", Name: "Save"}},
			Expect: []plan.Expect{
				{Subject: "element", Path: "h1", Op: "equals", Value: json.RawMessage(`"Saved"`)},
				{Subject: "element", Path: ".error", Op: "exists", Not: true},
			}},
	}}}}
	r := &run.Report{Schema: run.Schema, Status: run.Failed, Summary: run.Summary{Failed: 1},
		Scenarios: []run.Scenario{{ID: "UI-1", Title: "Save", Status: run.Failed, Steps: []run.Step{
			{ID: "UI-1.1", Name: "Press Save", Status: run.Failed,
				Expects: []run.ExpectResult{
					{Subject: "element", Path: "h1", Op: "equals", Expected: json.RawMessage(`"Saved"`), Actual: json.RawMessage(`"Draft"`), Status: run.Failed},
					{Subject: "element", Path: ".error", Op: "exists", Status: run.Passed},
				},
				Attachments: []run.Attachment{
					{Name: "Screenshot when the step stopped", Path: "shots/f.png", Type: "image/png"},
					{Name: "Escape", Path: "../" + filepath.Base(filepath.Dir(outside)) + "/secret.png", Type: "image/png"},
					{Name: "Absolute", Path: outside, Type: "image/png"},
					{Name: "Link out", Path: "link.png", Type: "image/png"},
					{Name: "Not a picture", Path: "notes.txt", Type: "image/png"},
				}},
		}}}}
	out, err := EvidencePage(r, p, nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{
		"Click the Save button",
		`h1 has the text &#34;Saved&#34;`,
		".error is not on the page",
		"data:image/png;base64,",
		"Absolute: " + outside,
		"Not a picture: notes.txt",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if n := strings.Count(page, "data:image/png;base64,"); n != 1 {
		t.Errorf("put %d pictures into the page, want only the one inside the folder", n)
	}
	if strings.Contains(page, "expected <code>") {
		t.Error("an element check repeats its value after the words that already say it")
	}
	if noDir, _ := EvidencePage(r, p, nil, ""); strings.Contains(string(noDir), "data:image") {
		t.Error("read a picture with no test folder given")
	}
}

func TestEvidenceNotCheck(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "A", Steps: []plan.Step{
		{ID: "A.1", Kind: "http", Request: &plan.Request{Method: "GET", URL: "/x"},
			Expect: []plan.Expect{{Subject: "json", Path: "$.state", Op: "equals", Value: json.RawMessage(`"GONE"`), Not: true}}},
	}}}}
	r := &run.Report{Schema: run.Schema, Status: run.Passed, Summary: run.Summary{Passed: 1},
		Scenarios: []run.Scenario{{ID: "A", Status: run.Passed, Steps: []run.Step{{ID: "A.1", Name: "Get", Status: run.Passed,
			Expects: []run.ExpectResult{{Subject: "json", Path: "$.state", Op: "equals", Expected: json.RawMessage(`"GONE"`), Status: run.Passed}}}}}}}
	out, err := EvidencePage(r, p, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "expected not <code>&#34;GONE&#34;</code>") {
		t.Error("a check with not doesn't say so")
	}
}

// HONEY-221 R5: a cli step shows its command, exit code, stdout and stderr.
func TestEvidenceCLIStep(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "A", Steps: []plan.Step{
		{ID: "A.1", Kind: plan.KindCLI, CLI: &plan.CLI{Command: "envstack", Args: []string{"version", "--json"}}},
		{ID: "A.2", Kind: plan.KindCLI, CLI: &plan.CLI{Command: "envstack", Args: []string{"nope"}}},
		{ID: "A.3", Kind: plan.KindCLI, CLI: &plan.CLI{Command: "sh", Args: []string{"-c", `echo "it's {{x}}"`}}},
		{ID: "A.4", Kind: plan.KindWait, Wait: &plan.Wait{Step: "A.3"}},
	}}}}
	zero, two := 0, 2
	r := &run.Report{Schema: run.Schema, Status: run.Failed, Summary: run.Summary{Passed: 1, Failed: 1},
		Scenarios: []run.Scenario{{ID: "A", Status: run.Failed, Steps: []run.Step{
			{ID: "A.1", Name: "Version", Status: run.Passed, Response: &run.Response{ExitCode: &zero, Stdout: `{"version":"dev"}`}},
			{ID: "A.2", Name: "Unknown", Status: run.Failed, Response: &run.Response{ExitCode: &two, Stderr: "unknown command\n"}},
			{ID: "A.3", Name: "Quote", Status: run.Passed, Response: &run.Response{ExitCode: &zero, Stdout: "it's 1\n"}},
			{ID: "A.4", Name: "Wait", Status: run.Passed, Tries: 2, Response: &run.Response{ExitCode: &zero, Stdout: "waited out\n"}},
		}}}}
	out, err := EvidencePage(r, p, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{
		`<span class="meth">CLI</span> envstack version --json`,
		"Output · exit 0", "Output · exit 2",
		`<div class="jl"><span class="jk">&#34;version&#34;</span>: <span class="js">&#34;dev&#34;</span></div>`, // stdout JSON highlighted
		"unknown command",
		`<span class="meth">CLI</span> sh -c &#39;echo &#34;it&#39;\&#39;&#39;s {{x}}&#34;&#39;`, // quoted as a shell takes it
		"waited out", // a wait on a command shows its output
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "0xc0") {
		t.Error("the exit code printed as a pointer")
	}
}

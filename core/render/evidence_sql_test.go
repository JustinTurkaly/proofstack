package render

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func sqlRun() *run.Report {
	return &run.Report{
		Schema: run.Schema, Plan: run.PlanRef{Title: "Campaign rows"}, Format: "hurl",
		StartedAt: time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC), Status: run.Failed,
		Summary: run.Summary{Passed: 1, Failed: 1},
		Scenarios: []run.Scenario{{ID: "S-1", Title: "Saved", Status: run.Failed, Steps: []run.Step{
			{ID: "S-1.1", Name: "Row is saved", Status: run.Passed,
				Expects: []run.ExpectResult{{Subject: "row_count", Op: "equals", Expected: json.RawMessage(`1`), Actual: json.RawMessage(`1`), Status: run.Passed}},
				Query: &run.Query{Connection: "db", Text: "select id, status, note\nfrom campaigns\nwhere id = $1", Params: []string{"c-7"},
					Columns: []string{"id", "status", "note"}, Rows: [][]string{{"c-7", "draft", run.Null}}, RowCount: 1}},
			{ID: "S-1.2", Name: "Status is active", Status: run.Failed,
				Expects: []run.ExpectResult{{Subject: "row", Path: "row 0, column status", Op: "equals", Expected: json.RawMessage(`"active"`), Actual: json.RawMessage(`"draft"`), Status: run.Failed}},
				Query:   &run.Query{Connection: "db", Text: "select status from campaigns", Columns: []string{"status"}, Rows: [][]string{{"draft"}}, RowCount: 1}},
		}}},
	}
}

func TestEvidenceSQLStep(t *testing.T) {
	out, err := EvidencePage(sqlRun(), nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{
		`<span class="meth">SQL</span> select id, status, note from campaigns where id = $1`,
		"read-only",
		"<th>status</th>",
		`<td class="null" title="NULL">NULL</td>`,
		`<code>c-7</code>`,
		`data-proofstack="run-query"`,
		"Run query",
		"Row 0, column status: expected <code>&#34;active&#34;</code>",
		"Got <code>&#34;draft&#34;</code>",
		"Row count: expected <code>1</code>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script") {
		t.Error("the evidence page has a script")
	}
}

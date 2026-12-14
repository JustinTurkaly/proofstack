package hurl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

func sqlPlan() *plan.Plan {
	row := 0
	return &plan.Plan{Schema: plan.Schema, Title: "mix", Vars: []plan.Var{{Name: "base_url", Value: "http://x"}, {Name: "db", Secret: true}},
		Scenarios: []plan.Scenario{
			{ID: "S-1", Title: "mix", Steps: []plan.Step{
				{ID: "S-1.1", Kind: plan.KindHTTP, Name: "Get it", Request: &plan.Request{Method: "GET", URL: "{{base_url}}/a"},
					Expect:  []plan.Expect{{Subject: "status", Op: "equals", Value: json.RawMessage(`200`)}},
					Capture: []plan.Capture{{Name: "id", Subject: "json", Path: "$.id"}}},
				{ID: "S-1.2", Kind: plan.KindSQL, Name: "Row saved", Covers: []string{"R1"}, Critical: true,
					SQL:    &plan.SQL{Connection: "db", Query: "select status\nfrom t\nwhere id = $1", Params: []json.RawMessage{json.RawMessage(`"{{id}}"`)}},
					Expect: []plan.Expect{{Subject: "row", Row: &row, Column: "status", Op: "equals", Value: json.RawMessage(`"active"`)}},
					Retry:  &plan.Retry{Count: 3, IntervalMs: 200}},
				{ID: "S-1.3", Kind: plan.KindHTTP, Name: "Get again", Request: &plan.Request{Method: "GET", URL: "{{base_url}}/b"},
					Expect: []plan.Expect{{Subject: "status", Op: "equals", Value: json.RawMessage(`200`)}}},
			}},
			{ID: "S-2", Title: "sql only", Steps: []plan.Step{
				{ID: "S-2.1", Kind: plan.KindSQL, Name: "Count", SQL: &plan.SQL{Connection: "db", Query: "select 1", Write: true},
					Expect: []plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}}},
			}},
		}}
}

func TestSQLRoundTrip(t *testing.T) {
	want := sqlPlan()
	files, gaps := Emit(want)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i, sc := range got.Scenarios {
		for j, st := range sc.Steps {
			st.Source = nil
			w := want.Scenarios[i].Steps[j]
			if !reflect.DeepEqual(st, w) {
				a, _ := json.Marshal(st)
				b, _ := json.Marshal(w)
				t.Errorf("step %s read back as\n%s\nwant\n%s", w.ID, a, b)
			}
		}
	}
	if s := got.Scenarios[0].Steps[1].Source; s == nil || s.Line == 0 {
		t.Error("the sql step has no source line")
	}
	if !strings.Contains(string(files[0].Data), "# @sql\n") {
		t.Errorf("no @sql block:\n%s", files[0].Data)
	}
}

func TestSQLBlockErrors(t *testing.T) {
	for name, text := range map[string]string{
		"no end":   "# @step S.1\n# q\n# @sql\n# {\"sql\": {\"connection\": \"db\", \"query\": \"select 1\"}}\n",
		"bad json": "# @step S.1\n# q\n# @sql\n# {\"sql\": \n# @end\n",
		"unknown":  "# @step S.1\n# q\n# @sql\n# {\"sql\": {\"connection\": \"db\", \"query\": \"select 1\"}, \"teleport\": 1}\n# @end\n",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.hurl"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadPlan(dir); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A hand edit can leave a blank or bare "#" line between a block's @step,
// name and "# @sql" lines; the block must still keep its own @step, and
// the next request must keep its own.
func TestSQLBlockKeepsItsStepAcrossGaps(t *testing.T) {
	files, gaps := Emit(sqlPlan())
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	text := string(files[0].Data)
	edited := strings.Replace(text, "# Row saved\n# @sql\n", "#\n# Row saved\n\n#\n# @sql\n", 1)
	if edited == text {
		t.Fatalf("test could not find the block to edit:\n%s", text)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, files[0].Name), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range files[1:] {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	steps := got.Scenarios[0].Steps
	if len(steps) != 3 || steps[1].ID != "S-1.2" || steps[1].Kind != plan.KindSQL || steps[1].Name != "Row saved" || steps[2].ID != "S-1.3" {
		b, _ := json.Marshal(steps)
		t.Errorf("steps read back as %s", b)
	}
}

func TestSeedRoundTrip(t *testing.T) {
	want := &plan.Plan{Schema: plan.Schema, Title: "seed", Vars: []plan.Var{{Name: "base_url", Value: "http://x"}},
		Scenarios: []plan.Scenario{{ID: "S-1", Title: "seeded", Steps: []plan.Step{
			{ID: "S-1.1", Kind: plan.KindSeed, Name: "Make a draft", Covers: []string{"R1"},
				Seed: &plan.Seed{Factory: "db.app.drafts:active", Count: 2, As: "draft", Set: []plan.Pair{{Name: "name", Value: "Spring"}}}},
			{ID: "S-1.2", Kind: plan.KindHTTP, Name: "Get it", Request: &plan.Request{Method: "GET", URL: "{{base_url}}/d/{{draft_id}}"},
				Expect: []plan.Expect{{Subject: "status", Op: "equals", Value: json.RawMessage(`200`)}}},
			{ID: "S-1.3", Kind: plan.KindSeed, Name: "Load demo", Seed: &plan.Seed{Dataset: "demo"}},
		}}}}
	files, gaps := Emit(want)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	if !strings.Contains(string(files[0].Data), "# @seed\n") {
		t.Errorf("no @seed block:\n%s", files[0].Data)
	}
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for j, st := range got.Scenarios[0].Steps {
		st.Source = nil
		if w := want.Scenarios[0].Steps[j]; !reflect.DeepEqual(st, w) {
			a, _ := json.Marshal(st)
			b, _ := json.Marshal(w)
			t.Errorf("step %s read back as\n%s\nwant\n%s", w.ID, a, b)
		}
	}
}

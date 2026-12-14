package sqlrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func intp(i int) *int { return &i }

func fixed(rows *Rows, err error) Querier {
	return func(ctx context.Context, conn, query string, params []any, write bool) (*Rows, error) {
		return rows, err
	}
}

var twoRows = &Rows{
	Columns: []string{"id", "name", "api_token"},
	Values:  [][]any{{1.0, "Kit", "tok-secret"}, {2.0, nil, "tok-other"}},
}

const conn = "postgres://app:hunter22@db.example:5432/app"

func step(expect []plan.Expect, capture []plan.Capture) plan.Step {
	return plan.Step{ID: "S.1", Name: "rows", Kind: plan.KindSQL,
		SQL:    &plan.SQL{Connection: "db", Query: "select * from t where name = $1", Params: []json.RawMessage{json.RawMessage(`"{{who}}"`)}},
		Expect: expect, Capture: capture}
}

func TestStepChecksAndCaptures(t *testing.T) {
	st := step([]plan.Expect{
		{Subject: "row_count", Op: "equals", Value: json.RawMessage(`2`)},
		{Subject: "row", Row: intp(0), Column: "name", Op: "equals", Value: json.RawMessage(`"Kit"`)},
		{Subject: "row", Row: intp(1), Column: "name", Op: "exists", Not: true},
		{Subject: "column", Column: "id", Op: "contains", Value: json.RawMessage(`2`)},
	}, []plan.Capture{
		{Name: "first", Subject: "row", Row: intp(0), Column: "id"},
		{Name: "names", Subject: "column", Column: "name"},
	})
	mask := run.NewMasker(nil)
	out, caps := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, mask, fixed(twoRows, nil))
	if out.Status != run.Passed {
		t.Fatalf("status %s: %+v", out.Status, out)
	}
	if caps["first"] != "1" || caps["names"] != `["Kit",null]` {
		t.Errorf("captures %v", caps)
	}
	q := out.Query
	if q.Connection != "db" || q.RowCount != 2 || len(q.Rows) != 2 || q.Params[0] != "Kit" {
		t.Errorf("query record %+v", q)
	}
	if q.Rows[1][1] != run.Null {
		t.Errorf("a NULL shows as %q", q.Rows[1][1])
	}
	if q.Rows[0][2] != run.Masked {
		t.Errorf("a secret-named column shows %q", q.Rows[0][2])
	}
}

func TestStepFailsWithExpectedAndGot(t *testing.T) {
	st := step([]plan.Expect{
		{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)},
		{Subject: "row", Row: intp(5), Column: "name", Op: "equals", Value: json.RawMessage(`"Kit"`)},
		{Subject: "row", Row: intp(0), Column: "nope", Op: "exists"},
	}, nil)
	out, _ := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, run.NewMasker(nil), fixed(twoRows, nil))
	if out.Status != run.Failed {
		t.Fatalf("status %s", out.Status)
	}
	if string(out.Expects[0].Actual) != "2" || string(out.Expects[0].Expected) != "1" {
		t.Errorf("row_count expected/got %s/%s", out.Expects[0].Expected, out.Expects[0].Actual)
	}
	if out.Expects[1].Actual != nil || !strings.Contains(out.Expects[1].Message, "no row 5") {
		t.Errorf("a missing row: %+v", out.Expects[1])
	}
	if !strings.Contains(out.Expects[2].Message, `no column "nope"`) {
		t.Errorf("a missing column: %+v", out.Expects[2])
	}
}

// R8: the connection string and its password never reach the run.
func TestConnectionStringNeverInRun(t *testing.T) {
	leak := errors.New("dial failed for " + conn + " (password hunter22)")
	st := step(nil, nil)
	mask := run.NewMasker(nil)
	out, _ := Step(context.Background(), st, map[string]string{"db": conn, "who": "hunter22"}, mask, fixed(nil, leak))
	b, _ := json.Marshal(out)
	if strings.Contains(string(b), "hunter22") || strings.Contains(string(b), "db.example") && strings.Contains(string(b), "app:") {
		t.Errorf("the run holds the connection string: %s", b)
	}
	if out.Status != run.Errored {
		t.Errorf("status %s", out.Status)
	}
}

func TestRetryUntilRowAppears(t *testing.T) {
	calls := 0
	q := func(ctx context.Context, conn, query string, params []any, write bool) (*Rows, error) {
		calls++
		if calls < 3 {
			return &Rows{Columns: []string{"id"}}, nil
		}
		return &Rows{Columns: []string{"id"}, Values: [][]any{{7.0}}}, nil
	}
	st := step([]plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}}, nil)
	st.Retry = &plan.Retry{Count: 4, IntervalMs: 1}
	out, _ := Step(context.Background(), st, map[string]string{"db": conn, "who": "x"}, run.NewMasker(nil), q)
	if out.Status != run.Passed || out.Tries != 3 {
		t.Errorf("status %s after %d tries", out.Status, out.Tries)
	}
}

func TestNoConnection(t *testing.T) {
	st := step(nil, nil)
	st.SQL.Connection = "proofstack_test_unset_conn"
	out, _ := Step(context.Background(), st, map[string]string{"who": "x"}, run.NewMasker(nil), fixed(twoRows, nil))
	if out.Status != run.Errored || !strings.Contains(out.Error, "PROOFSTACK_TEST_UNSET_CONN") {
		t.Errorf("%s: %s", out.Status, out.Error)
	}
}

func TestParams(t *testing.T) {
	vals, shown, err := Params([]json.RawMessage{
		json.RawMessage(`"{{id}}"`), json.RawMessage(`"id-{{id}}"`), json.RawMessage(`3`), json.RawMessage(`2.5`),
		json.RawMessage(`null`), json.RawMessage(`true`), json.RawMessage(`{"a":1}`),
	}, map[string]string{"id": "42"})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{"42", "id-42", int64(3), 2.5, nil, true, `{"a":1}`}
	for i := range want {
		if vals[i] != want[i] {
			t.Errorf("param %d is %#v, want %#v", i+1, vals[i], want[i])
		}
	}
	if shown[4] != run.Null {
		t.Errorf("null shows as %q", shown[4])
	}
	if _, _, err := Params([]json.RawMessage{json.RawMessage(`"{{nope}}"`)}, nil); err == nil {
		t.Error("a missing var gave no error")
	}
}

func TestRecordCapsRowsAndCells(t *testing.T) {
	rows := &Rows{Columns: []string{"n", "text"}}
	for i := 0; i < MaxRows+5; i++ {
		rows.Values = append(rows.Values, []any{float64(i), strings.Repeat("x", MaxCell+10)})
	}
	q := &run.Query{}
	record(q, rows, run.NewMasker(nil))
	if len(q.Rows) != MaxRows || !q.Truncated || q.RowCount != MaxRows+5 {
		t.Errorf("kept %d rows, truncated %v, count %d", len(q.Rows), q.Truncated, q.RowCount)
	}
	if n := len([]rune(q.Rows[0][1])); n > MaxCell+1 {
		t.Errorf("a cell kept %d characters", n)
	}
}

func TestDriver(t *testing.T) {
	for in, ok := range map[string]bool{
		"postgres://u@h/db": true, "postgresql://h/db": true, "host=h dbname=d": true,
		"sqlite:file.db": false, "mysql://h/db": false,
	} {
		if _, err := Driver(in); (err == nil) != ok {
			t.Errorf("Driver(%q): %v", in, err)
		}
	}
}

func TestSecrets(t *testing.T) {
	s := Secrets("postgres://u:p%40ss@h/db")
	found := false
	for _, x := range s {
		if x == "p@ss" {
			found = true
		}
	}
	if !found {
		t.Errorf("the decoded password is not masked: %q", s)
	}
	s = Secrets("host=h password='pw 1' dbname=d")
	if !strings.Contains(strings.Join(s, "|"), "|pw 1") {
		t.Errorf("key=value password not masked: %q", s)
	}
}

func TestSecretsInQueryString(t *testing.T) {
	s := Secrets("postgres://u@h/db?password=qp-secret&sslmode=disable")
	j := strings.Join(s, "|")
	if !strings.Contains(j, "|qp-secret") {
		t.Errorf("a ?password= value is not masked: %q", s)
	}
	if strings.Contains(j, "|qp-secret&") {
		t.Errorf("the key=value match ran past &: %q", s)
	}
}

func TestConnectionMustBeAName(t *testing.T) {
	st := step(nil, nil)
	st.SQL.Connection = conn // pasted in by hand
	out, _ := Step(context.Background(), st, map[string]string{"who": "x"}, run.NewMasker(nil), fixed(twoRows, nil))
	b, _ := json.Marshal(out)
	if out.Status != run.Errored || strings.Contains(string(b), "hunter22") || strings.Contains(string(b), "db.example") {
		t.Errorf("a connection string in sql.connection: %s", b)
	}
}

func TestSecretColumnsHiddenInChecksAndCaptures(t *testing.T) {
	st := step([]plan.Expect{
		{Subject: "row", Row: intp(0), Column: "api_token", Op: "equals", Value: json.RawMessage(`"nope"`)},
		{Subject: "column", Column: "api_token", Op: "contains", Value: json.RawMessage(`"nope"`)},
		{Subject: "row", Row: intp(0), Op: "exists"},
	}, nil)
	mask := run.NewMasker(nil)
	out, _ := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, mask, fixed(twoRows, nil))
	b, _ := json.Marshal(out)
	if strings.Contains(string(b), "tok-secret") || strings.Contains(string(b), "tok-other") {
		t.Errorf("a secret column shows in the checks: %s", b)
	}
	st = step([]plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`2`)}},
		[]plan.Capture{{Name: "copy", Subject: "row", Row: intp(0), Column: "api_token"}})
	out, raw := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, run.NewMasker(nil), fixed(twoRows, nil))
	b, _ = json.Marshal(out)
	if strings.Contains(string(b), "tok-secret") || raw["copy"] != "tok-secret" || !out.Captures[0].Masked {
		t.Errorf("a capture from a secret column: %s, raw %v", b, raw)
	}
}

// A capture from a secret-named column that holds a number must not add the
// number to the mask (it would cut it out of every duration and count), and
// a whole-row capture hides its secret-named cells, numbers included.
func TestSecretNumbersInCaptures(t *testing.T) {
	rows := &Rows{Columns: []string{"id", "author_id", "auth_code", "api_token"},
		Values: [][]any{{json.Number("7"), json.Number("1042"), json.Number("482913"), "tok-secret"}}}
	st := step([]plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}},
		[]plan.Capture{{Name: "author", Subject: "row", Row: intp(0), Column: "author_id"}, {Name: "whole", Subject: "row", Row: intp(0)}})
	mask := run.NewMasker(nil)
	out, raw := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, mask, fixed(rows, nil))
	if raw["author"] != "1042" || !strings.Contains(raw["whole"], "482913") {
		t.Errorf("the raw values for later steps changed: %v", raw)
	}
	whole := out.Captures[1].Value
	if strings.Contains(whole, "482913") || strings.Contains(whole, "tok-secret") || !strings.Contains(whole, `"id":7`) {
		t.Errorf("whole-row capture shows %s", whole)
	}
	r := &run.Report{Schema: run.Schema, Scenarios: []run.Scenario{{ID: "S", Steps: []run.Step{out, {ID: "T", DurationMs: 1042}}}}}
	if err := mask.Report(r); err != nil {
		t.Fatalf("masking the report broke it: %v", err)
	}
	if r.Scenarios[0].Steps[1].DurationMs != 1042 {
		t.Errorf("a duration was masked: %+v", r.Scenarios[0].Steps[1])
	}
}

// A number captured from a secret-named column stays hidden in the steps
// that use it later.
func TestSecretNumberHiddenWhenUsedLater(t *testing.T) {
	rows := &Rows{Columns: []string{"id", "auth_code"}, Values: [][]any{{json.Number("7"), json.Number("482913")}}}
	mask := run.NewMasker(nil)
	first := step([]plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}},
		[]plan.Capture{{Name: "code", Subject: "row", Row: intp(0), Column: "auth_code"}})
	_, raw := Step(context.Background(), first, map[string]string{"db": conn, "who": "Kit"}, mask, fixed(rows, nil))
	if raw["code"] != "482913" {
		t.Fatalf("raw code %q", raw["code"])
	}
	later := plan.Step{ID: "S.2", Name: "use", Kind: plan.KindSQL,
		SQL:    &plan.SQL{Connection: "db", Query: "select $1::int as n", Params: []json.RawMessage{json.RawMessage(`"{{code}}"`)}},
		Expect: []plan.Expect{{Subject: "row", Row: intp(0), Column: "n", Op: "equals", Value: json.RawMessage(`482913`)}}}
	echo := &Rows{Columns: []string{"n"}, Values: [][]any{{json.Number("482913")}}}
	out, _ := Step(context.Background(), later, map[string]string{"db": conn, "code": raw["code"]}, mask, fixed(echo, nil))
	r := &run.Report{Schema: run.Schema, Scenarios: []run.Scenario{{ID: "S", Steps: []run.Step{out, {ID: "T", DurationMs: 482913}}}}}
	if err := mask.Report(r); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(r.Scenarios[0].Steps[0])
	if strings.Contains(string(b), "482913") {
		t.Errorf("the captured secret shows in a later step: %s", b)
	}
	if r.Scenarios[0].Steps[1].DurationMs != 482913 {
		t.Error("a duration equal to the secret was masked")
	}
}

// A secret-named number equal to the year, captured for later steps, must
// not touch the report's times or break it.
func TestSecretYearKeepsTheReport(t *testing.T) {
	rows := &Rows{Columns: []string{"author_id", "session_count"}, Values: [][]any{{json.Number("2026"), json.Number("2026")}}}
	mask := run.NewMasker(nil)
	st := step([]plan.Expect{{Subject: "row", Row: intp(0), Column: "session_count", Op: "equals", Value: json.RawMessage(`2026`)}},
		[]plan.Capture{{Name: "author", Subject: "row", Row: intp(0), Column: "author_id"}})
	out, _ := Step(context.Background(), st, map[string]string{"db": conn, "who": "Kit"}, mask, fixed(rows, nil))
	r := &run.Report{Schema: run.Schema, StartedAt: time.Date(2026, 12, 14, 4, 0, 0, 5e8, time.UTC), Plan: run.PlanRef{Hash: "abc-2026"},
		Scenarios: []run.Scenario{{ID: "S", Steps: []run.Step{out}}}}
	if err := mask.Report(r); err != nil {
		t.Fatalf("the report broke: %v", err)
	}
	if r.StartedAt.Year() != 2026 || r.Plan.Hash != "abc-2026" {
		t.Errorf("machine fields changed: %v %q", r.StartedAt, r.Plan.Hash)
	}
}

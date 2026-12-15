package sqlrun

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestRowsExpect(t *testing.T) {
	rows := &Rows{Columns: []string{"id", "status", "body"}, Values: [][]any{
		{json.Number("1"), "queued", map[string]any{"platform": "a"}},
		{json.Number("2"), "sent", map[string]any{"platform": "b"}},
	}}
	mask := run.NewMasker(nil)
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	where := func(s string) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		_ = json.Unmarshal([]byte(s), &m)
		return m
	}
	cases := []struct {
		e      plan.Expect
		status string
		msg    string
	}{
		{plan.Expect{Subject: "rows", Op: "match", Value: raw(`{"id": 2, "status": "sent", "body.platform": "b"}`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "match", Value: raw(`{"id": 1, "status": "sent"}`)}, run.Failed, `closest is row 0: status is "queued", not "sent"`},
		{plan.Expect{Subject: "rows", Op: "match", Row: intp(0), Value: raw(`{"note": "x"}`)}, run.Failed, "note is missing"},
		{plan.Expect{Subject: "rows", Op: "match", Row: intp(5), Value: raw(`{"id": 1}`)}, run.Failed, "found 2 rows, so there is no row 5"},
		{plan.Expect{Subject: "rows", Op: "exists", Where: where(`{"status": "sent"}`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "exists", Where: where(`{"status": "failed"}`)}, run.Failed, `found 0 rows where status = "failed"; the read returned 2 rows`},
		{plan.Expect{Subject: "rows", Op: "absent", Where: where(`{"status": "failed"}`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "absent", Where: where(`{"status": "sent"}`)}, run.Failed, `found 1 row where status = "sent", first`},
		{plan.Expect{Subject: "rows", Op: "count", Value: raw(`2`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "count", Value: raw(`1`), Where: where(`{"body.platform": "b"}`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "count", Value: raw(`3`)}, run.Failed, "found 2 rows"},
		{plan.Expect{Subject: "rows", Op: "is_empty", Where: where(`{"id": 9}`)}, run.Passed, ""},
		{plan.Expect{Subject: "rows", Op: "exists", Not: true, Where: where(`{"id": 9}`)}, run.Passed, ""},
	}
	for i, c := range cases {
		got := Expect(c.e, rows, mask)
		if got.Status != c.status || !strings.Contains(got.Message, c.msg) {
			t.Errorf("case %d: %s %q, want %s %q", i, got.Status, got.Message, c.status, c.msg)
		}
	}
}

func TestEventually(t *testing.T) {
	n := 0
	read := func(_ context.Context, _ string, _ plan.Data) ([]Record, error) {
		n++
		if n < 3 {
			return nil, nil
		}
		return []Record{{"key": "k", "value": "v"}}, nil
	}
	st := plan.Step{ID: "S.1", Kind: plan.KindData,
		Data:       &plan.Data{Store: "redis", Connection: "cache", Command: []string{"GET", "k"}},
		Expect:     []plan.Expect{{Subject: "rows", Op: "match", Value: json.RawMessage(`{"value": "v"}`)}},
		Eventually: &plan.Eventually{TimeoutMs: 2000, IntervalMs: 20}}
	out, _ := DataStep(context.Background(), st, map[string]string{"cache": "redis://cache:6379"}, run.NewMasker(nil), read)
	if out.Status != run.Passed || out.Tries != 3 || out.WaitedMs < 40 {
		t.Fatalf("status %s, tries %d, waited %d ms: %s", out.Status, out.Tries, out.WaitedMs, out.Error)
	}

	n = -1000 // never passes in time
	st.Eventually = &plan.Eventually{TimeoutMs: 100, IntervalMs: 30}
	out, _ = DataStep(context.Background(), st, map[string]string{"cache": "redis://cache:6379"}, run.NewMasker(nil), read)
	if out.Status != run.Failed || out.Tries < 2 || out.WaitedMs > 400 || !strings.Contains(out.Error, "still failing after waiting") {
		t.Fatalf("status %s, tries %d, waited %d ms: %s", out.Status, out.Tries, out.WaitedMs, out.Error)
	}
}

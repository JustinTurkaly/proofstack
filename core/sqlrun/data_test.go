package sqlrun

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestDataStep(t *testing.T) {
	var got plan.Data
	read := func(_ context.Context, conn string, d plan.Data) ([]Record, error) {
		got = d
		if conn != "redis://:hunter2@cache:6379" {
			t.Errorf("conn = %q", conn)
		}
		return []Record{
			{"key": "order:7", "item": "pen", "qty": 2, "body": map[string]any{"campaign": map[string]any{"id": "c1"}}},
			{"key": "order:8", "item": "cup", "qty": 1},
		}, nil
	}
	st := plan.Step{ID: "S.1", Kind: plan.KindData, Name: "Order in the cache",
		Data:    &plan.Data{Store: "redis", Connection: "cache", Command: []string{"SCAN", "order:*"}, Where: []plan.Pair{{Name: "body.campaign.id", Value: "{{cid}}"}}},
		Expect:  []plan.Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}, {Subject: "row", Row: intp(0), Column: "qty", Op: "equals", Value: json.RawMessage(`2`)}},
		Capture: []plan.Capture{{Name: "item", Subject: "row", Row: intp(0), Column: "item"}}}
	mask := run.NewMasker(nil)
	out, caps := DataStep(context.Background(), st, map[string]string{"cache": "redis://:hunter2@cache:6379", "cid": "c1"}, mask, read)
	if out.Status != run.Passed {
		t.Fatalf("status %s: %s %+v", out.Status, out.Error, out.Expects)
	}
	if got.Where[0].Value != "c1" {
		t.Errorf("where not filled: %+v", got.Where)
	}
	if caps["item"] != "pen" {
		t.Errorf("captured %v", caps)
	}
	q := out.Query
	if q.Store != "redis" || q.Connection != "cache" || q.Text != "SCAN order:* where body.campaign.id = c1" || q.RowCount != 1 {
		t.Errorf("query %+v", q)
	}
	if q.Columns[0] != "key" {
		t.Errorf("key is not the first column: %v", q.Columns)
	}
	b, _ := json.Marshal(out)
	if strings.Contains(string(b), "hunter2") {
		t.Errorf("the address's password leaked: %s", b)
	}
}

func TestDataStepMissing(t *testing.T) {
	read := func(context.Context, string, plan.Data) ([]Record, error) {
		return nil, missing("Redis has no key %q", "order:9")
	}
	st := plan.Step{ID: "S.1", Kind: plan.KindData, Data: &plan.Data{Store: "redis", Connection: "cache", Command: []string{"GET", "order:9"}}}
	out, _ := DataStep(context.Background(), st, map[string]string{"cache": "redis://cache"}, run.NewMasker(nil), read)
	if out.Status != run.Failed || out.Error != `Redis has no key "order:9"` {
		t.Errorf("got %s %q", out.Status, out.Error)
	}
	out, _ = DataStep(context.Background(), st, map[string]string{}, run.NewMasker(nil), read)
	if out.Status != run.Errored || !strings.Contains(out.Error, "CACHE") {
		t.Errorf("no connection: got %s %q", out.Status, out.Error)
	}
	st.Data.Command = []string{"GET", "{{nope}}"}
	out, _ = DataStep(context.Background(), st, map[string]string{"cache": "redis://cache"}, run.NewMasker(nil), read)
	if out.Status != run.Errored || !strings.Contains(out.Error, "{{nope}}") {
		t.Errorf("unset var: got %s %q", out.Status, out.Error)
	}
}

func TestRecordRowsEmpty(t *testing.T) {
	rows := recordRows(nil)
	if rows.Count() != 0 || len(rows.Columns) != 1 {
		t.Errorf("rows %+v", rows)
	}
}

func TestKeyedAndDecode(t *testing.T) {
	if r := keyed("k", decodeValue(`{"item":"pen","key":"own"}`)); r["key"] != "own" || r["item"] != "pen" {
		t.Errorf("object: %v", r)
	}
	if r := keyed("k", decodeValue("pen")); r["key"] != "k" || r["value"] != "pen" {
		t.Errorf("scalar: %v", r)
	}
	if v := decodeValue("{not json"); v != "{not json" {
		t.Errorf("bad json kept as %v", v)
	}
}

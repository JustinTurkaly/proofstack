package sqlrun

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// fakeFormat writes each segment as plan.json and "runs" it: every step
// passes, unless its name is "fail", and each capture saves "v-<name>".
type fakeFormat struct {
	seen  []map[string]string // the vars each segment got
	segs  []string            // the scenario ids in each segment
	plans []plan.Plan         // each segment's plan
}

func (f *fakeFormat) emit(p *plan.Plan) ([]backend.File, []backend.Gap) {
	b, _ := json.Marshal(p)
	return []backend.File{{Name: "plan.json", Data: b}}, nil
}

func (f *fakeFormat) run(ctx context.Context, dir string, vars map[string]string) (*run.Report, map[string]string, string, error) {
	f.seen = append(f.seen, vars)
	b, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		return nil, nil, "", err
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, nil, "", err
	}
	f.plans = append(f.plans, p)
	r := &run.Report{}
	caps := map[string]string{}
	var ids []string
	for _, sc := range p.Scenarios {
		ids = append(ids, sc.ID)
	}
	f.segs = append(f.segs, strings.Join(ids, " "))
	for _, sc := range p.Scenarios {
		out := run.Scenario{ID: sc.ID, Title: sc.Title}
		for _, st := range sc.Steps {
			s := run.Step{ID: st.ID, Name: st.Name, Status: run.Passed,
				Attachments: []run.Attachment{{Name: "shot", Path: "shot.png"}}}
			if st.Name == "fail" {
				s.Status = run.Failed
			}
			for _, c := range st.Capture {
				caps[c.Name] = "v-" + c.Name
				s.Captures = append(s.Captures, run.Captured{Name: c.Name, Value: "v-" + c.Name})
			}
			out.Steps = append(out.Steps, s)
		}
		out.Status = run.ScenarioStatus(out.Steps)
		r.Scenarios = append(r.Scenarios, out)
	}
	// A back end may echo anything on stderr, a secret included.
	return r, caps, "segment log: password pw-in-log", nil
}

func TestInterleave(t *testing.T) {
	http := func(id, name string, capture ...string) plan.Step {
		st := plan.Step{ID: id, Name: name, Kind: plan.KindHTTP, Request: &plan.Request{Method: "GET", URL: "/"}}
		for _, c := range capture {
			st.Capture = append(st.Capture, plan.Capture{Name: c, Subject: "json", Path: "$.x"})
		}
		return st
	}
	sql := func(id string, param string, capture ...string) plan.Step {
		st := plan.Step{ID: id, Name: "query", Kind: plan.KindSQL, SQL: &plan.SQL{Connection: "db", Query: "select $1 as x",
			Params: []json.RawMessage{json.RawMessage(`"{{` + param + `}}"`)}}}
		for _, c := range capture {
			st.Capture = append(st.Capture, plan.Capture{Name: c, Subject: "row", Row: intp(0), Column: "x"})
		}
		return st
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "t", Vars: []plan.Var{{Name: "db", Secret: true}}, Scenarios: []plan.Scenario{
		{ID: "A", Title: "plain", Steps: []plan.Step{http("A.1", "one")}},
		{ID: "B", Title: "mixed", Steps: []plan.Step{http("B.1", "get", "id"), sql("B.2", "id", "row_x"), http("B.3", "use", "z")}},
		{ID: "C", Title: "stops", Steps: []plan.Step{http("C.1", "fail"), sql("C.2", "nope"), http("C.3", "after")}},
		{ID: "D", Title: "plain too", Steps: []plan.Step{http("D.1", "two")}},
		{ID: "E", Title: "plain three", Steps: []plan.Step{http("E.1", "three")}},
	}}
	var queried []any
	q := func(ctx context.Context, conn, query string, params []any, write bool) (*Rows, error) {
		queried = append(queried, params...)
		return &Rows{Columns: []string{"x"}, Values: [][]any{{params[0]}}}, nil
	}
	f := &fakeFormat{}
	dir := t.TempDir()
	r, _, stderr, err := Interleave(context.Background(), Folder{Dir: dir, Plan: p, Format: "fake", Emit: f.emit, Run: f.run,
		Vars: []plan.RunVar{{Name: "db", Value: "postgres://u:pw-in-log@h/d", Secret: true}}, Query: q})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, sc := range r.Scenarios {
		order = append(order, sc.ID)
	}
	if want := `["A","B","C","D","E"]`; fmtList(order) != want {
		t.Errorf("scenarios in order %v, want %s", order, want)
	}
	// In plan order: A, B's two segments, C's first, then D and E together.
	if want := `["A","B","B","C","D E"]`; fmtList(f.segs) != want {
		t.Errorf("segments ran %v, want %s", f.segs, want)
	}
	for _, v := range f.seen {
		if _, ok := v["db"]; ok {
			t.Error("a segment got the connection string")
		}
	}
	for _, sp := range f.plans {
		for _, v := range sp.Vars {
			if v.Name == "db" {
				t.Error("a segment's plan declares the connection var, so its run could load it")
			}
		}
	}
	if !strings.Contains(stderr, "segment log") || strings.Contains(stderr, "pw-in-log") {
		t.Errorf("segment stderr not masked: %q", stderr)
	}
	if len(queried) != 1 || queried[0] != "v-id" {
		t.Errorf("the query got %v, want the captured id", queried)
	}
	if f.seen[2]["row_x"] != "v-id" {
		t.Errorf("the step after the query got row_x %q", f.seen[2]["row_x"])
	}
	b := r.Scenarios[1]
	if b.Status != run.Passed || len(b.Steps) != 3 || b.Steps[1].Query == nil {
		t.Errorf("scenario B: %+v", b)
	}
	if got := b.Steps[0].Attachments[0].Path; got != ".proofstack/segments/002/shot.png" {
		t.Errorf("attachment path %q", got)
	}
	c := r.Scenarios[2]
	if c.Steps[1].Status != run.Skipped || c.Steps[2].Status != run.Skipped || c.Status != run.Failed {
		t.Errorf("scenario C did not stop at its failure: %+v", c.Steps)
	}
	if r.Status != run.Failed || r.Summary.Passed != 6 {
		t.Errorf("run %s, %+v", r.Status, r.Summary)
	}
}

func fmtList(s []string) string { b, _ := json.Marshal(s); return string(b) }

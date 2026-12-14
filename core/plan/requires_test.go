package plan

import (
	"encoding/json"
	"testing"
)

func TestRequiresRoundTripThroughMeta(t *testing.T) {
	p := &Plan{Title: "t", Requires: &Requires{Stack: "notes", UnderTest: []any{"api"}, Dataset: "two"},
		Scenarios: []Scenario{{ID: "A"}, {ID: "B", Requires: &Requires{Modes: map[string]string{"prices": "real"}}}}}
	b, err := json.Marshal(MetaOf(p))
	if err != nil {
		t.Fatal(err)
	}
	var m Meta
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	back := &Plan{Scenarios: []Scenario{{ID: "A"}, {ID: "B"}}}
	m.ApplyRequires(back)
	if back.Requires == nil || back.Requires.Stack != "notes" || back.Scenarios[0].Requires != nil || back.Scenarios[1].Requires.Modes["prices"] != "real" {
		t.Fatalf("requires didn't come back: %s", b)
	}
	r := back.For(&back.Scenarios[1])
	if r.Dataset != "two" || r.Modes["prices"] != "real" || r.Stack != "notes" {
		t.Errorf("For: %+v", r)
	}
	// The schema lets a scenario have requires when the plan has none.
	if r := MergeRequires(nil, &Requires{Dataset: "x"}); r == nil || r.Dataset != "x" {
		t.Errorf("a scenario's own requires was dropped: %+v", r)
	}
	if MergeRequires(nil, nil) != nil {
		t.Error("no requires at all made an environment")
	}
}

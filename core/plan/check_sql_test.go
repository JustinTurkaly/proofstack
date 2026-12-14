package plan

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCheckSQL(t *testing.T) {
	p := &Plan{Vars: []Var{{Name: "db", Value: "postgres://u:pw@h/d"}}, Scenarios: []Scenario{{ID: "S", Steps: []Step{
		{ID: "S.1", Kind: KindSQL, SQL: &SQL{Connection: "db", Query: "select 1"},
			Expect: []Expect{{Subject: "status", Op: "equals", Value: json.RawMessage(`200`)}}},
	}}}}
	var msgs []string
	for _, e := range Check(p) {
		msgs = append(msgs, e.Path+": "+e.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"$.vars[0].value: holds the connection string", "no status to check"} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem says %q in:\n%s", want, all)
		}
	}
	p.Vars[0].Value = ""
	p.Scenarios[0].Steps[0].Expect = nil
	if errs := Check(p); len(errs) > 0 {
		t.Errorf("a good sql step: %v", errs)
	}
}

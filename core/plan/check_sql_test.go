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

func TestCheckSQLMore(t *testing.T) {
	sql := func(id string) Step {
		return Step{ID: id, Kind: KindSQL, SQL: &SQL{Connection: "db", Query: "select 1"}}
	}
	cli := func(id string) Step { return Step{ID: id, Kind: KindCLI, CLI: &CLI{Command: "true"}} }
	pasted := sql("S.1")
	pasted.SQL.Connection = "postgres://u:pw@h/d"
	writeRetry := sql("S.2")
	writeRetry.SQL.Write, writeRetry.Retry = true, &Retry{Count: 2}
	rowOnCLI := cli("S.3")
	rowOnCLI.Expect = []Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`)}}
	waitOnSQL := Step{ID: "S.4", Kind: KindWait, Wait: &Wait{Step: "S.2", TimeoutMs: 1000}}
	waitAcross := Step{ID: "S.5", Kind: KindWait, Wait: &Wait{Step: "S.3", TimeoutMs: 1000}}
	p := &Plan{Vars: []Var{{Name: "db"}}, Scenarios: []Scenario{{ID: "S", Steps: []Step{
		pasted, writeRetry, rowOnCLI, sql("S.6"), waitOnSQL, waitAcross,
	}}}}
	var msgs []string
	for _, e := range Check(p) {
		msgs = append(msgs, e.Path+": "+e.Message)
	}
	all := strings.Join(msgs, "\n")
	if strings.Contains(all, "pw@h") {
		t.Errorf("a problem quotes the connection string:\n%s", all)
	}
	for _, want := range []string{
		"steps[0].sql.connection: is not a var name",
		"steps[1].retry: would run the write again",
		"steps[2].expect: row_count is checked only on a sql step",
		`steps[4].wait.step: "S.2" is a sql step`,
		`steps[5].wait.step: a sql step stands between "S.3"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem says %q in:\n%s", want, all)
		}
	}
}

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
		"steps[2].expect: row_count is checked only on a sql, data or live step",
		`steps[4].wait.step: "S.2" is a sql step`,
		`steps[5].wait.step: a sql, seed, data, live or speed step stands between "S.3"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem says %q in:\n%s", want, all)
		}
	}
}

func TestCheckSeed(t *testing.T) {
	seed := func(id string, sd Seed) Step { return Step{ID: id, Kind: KindSeed, Seed: &sd} }
	withExpect := seed("S.5", Seed{Factory: "f"})
	withExpect.Expect = []Expect{{Subject: "status", Op: "equals", Value: json.RawMessage(`200`)}}
	cases := map[string]Step{
		"neither":          seed("S.1", Seed{}),
		"both":             seed("S.2", Seed{Factory: "f", Dataset: "d"}),
		"dataset":          seed("S.3", Seed{Dataset: "d", Count: 2}),
		"var name":         seed("S.4", Seed{Factory: "f", As: "1bad"}),
		"nothing to check": withExpect,
	}
	for want, st := range cases {
		p := &Plan{Scenarios: []Scenario{{ID: "S", Steps: []Step{st}}}}
		var msgs []string
		for _, e := range Check(p) {
			msgs = append(msgs, e.Message)
		}
		if !strings.Contains(strings.ToLower(strings.Join(msgs, "\n")), want) {
			t.Errorf("%s: no problem says %q: %v", st.ID, want, msgs)
		}
	}
	good := &Plan{Scenarios: []Scenario{{ID: "S", Steps: []Step{
		seed("S.1", Seed{Factory: "db.app.drafts:active", Count: 2, As: "d", Set: []Pair{{Name: "name", Value: "x"}}}),
		seed("S.2", Seed{Dataset: "demo"}),
	}}}}
	if errs := Check(good); len(errs) > 0 {
		t.Errorf("good seed steps: %v", errs)
	}
}

func TestCheckData(t *testing.T) {
	p := &Plan{Vars: []Var{{Name: "cache", Value: "redis://:pw@cache"}}, Scenarios: []Scenario{{ID: "S", Steps: []Step{
		{ID: "S.1", Kind: KindData, Data: &Data{Store: "redis", Connection: "cache", Command: []string{"DEL", "k"}}},
		{ID: "S.2", Kind: KindData, Data: &Data{Store: "redis", Connection: "c", Command: []string{"GET"}}},
		{ID: "S.3", Kind: KindData, Data: &Data{Store: "aerospike", Connection: "kv", Set: "orders", Topic: "x"}},
		{ID: "S.4", Kind: KindData, Data: &Data{Store: "postgres", Connection: "m"}},
		{ID: "S.5", Kind: KindData, Data: &Data{Store: "pulsar", Connection: "bus", Topic: "orders"}, Expect: []Expect{{Subject: "status", Op: "equals"}}},
		{ID: "S.6", Kind: KindWait, Wait: &Wait{Step: "S.5", TimeoutMs: 10}},
	}}}}
	var got []string
	for _, e := range Check(p) {
		got = append(got, e.Path+": "+e.Message)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		`$.vars[0].value: holds a password in the address`,
		`steps[0].data.command: "DEL" is not a read`,
		`steps[1].data.command: GET takes 2 words, not 1`,
		`steps[2].data: an Aerospike read needs namespace and set`,
		`steps[2].data.topic: is set, but the aerospike read doesn't use it`,
		`steps[3].data.store: "postgres" is not a store`,
		`steps[4].expect: a data step has no status to check`,
		`steps[5].wait.step: "S.5" is a data step`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem says %q in:\n%s", want, all)
		}
	}
}

func TestCheckRows(t *testing.T) {
	p := &Plan{Schema: Schema, Title: "t", Vars: []Var{{Name: "db"}}, Scenarios: []Scenario{{ID: "S", Title: "s", Steps: []Step{
		{ID: "S.1", Kind: KindSQL, Name: "n", SQL: &SQL{Connection: "db", Query: "select 1"},
			Eventually: &Eventually{TimeoutMs: 0},
			Expect: []Expect{
				{Subject: "rows", Op: "match", Value: json.RawMessage(`[1]`)},
				{Subject: "rows", Op: "equals", Value: json.RawMessage(`1`)},
				{Subject: "rows", Op: "count", Value: json.RawMessage(`1.5`)},
				{Subject: "rows", Op: "absent", Value: json.RawMessage(`1`)},
				{Subject: "row_count", Op: "equals", Value: json.RawMessage(`1`), Where: map[string]json.RawMessage{"a": json.RawMessage(`1`)}},
			}},
		{ID: "S.2", Kind: KindSQL, Name: "n", SQL: &SQL{Connection: "db", Query: "select 1"},
			Retry: &Retry{Count: 2}, Eventually: &Eventually{TimeoutMs: 100}},
	}}}}
	var msgs []string
	for _, pr := range Check(p) {
		msgs = append(msgs, pr.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		"must be more than 0",
		"must be an object of the fields a row holds",
		`"equals" is not a check on rows`,
		"must be a whole number of rows",
		"is not used by absent",
		"narrows rows only for subject rows",
		"a step waits one way",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem says %q; got:\n%s", want, all)
		}
	}
}

func TestCheckDataPlugin(t *testing.T) {
	p := &Plan{Scenarios: []Scenario{{ID: "S", Steps: []Step{
		{ID: "S.1", Kind: KindData, Data: &Data{Store: "jsonfile", Connection: "docs", Path: "customers", Key: "1"}, Expect: []Expect{{Subject: "row_count", Op: "equals", Value: json.RawMessage("1")}}},
		{ID: "S.2", Kind: KindData, Data: &Data{Store: "jsonfile", Connection: "docs", Topic: "orders"}},
	}}}}
	var got []string
	for _, pr := range Check(p) {
		got = append(got, pr.Path+": "+pr.Message)
	}
	if len(got) != 1 || !strings.Contains(got[0], "steps[1].data.topic: is set, but the jsonfile read doesn't use it") {
		t.Fatalf("got %q", got)
	}
}

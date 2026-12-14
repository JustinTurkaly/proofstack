package plan

import (
	"encoding/json"
	"strings"
	"testing"
)

func blockPlan(t *testing.T, doc string) *Plan {
	t.Helper()
	var p Plan
	if err := json.Unmarshal([]byte(doc), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

const blocksDoc = `{
  "schema": "proofstack.plan/v1", "title": "t",
  "blocks": [
    {"id": "advertiser", "title": "An advertiser", "params": [{"name": "name"}],
     "steps": [{"id": "make", "kind": "http", "name": "Make {{param.name}}",
       "request": {"method": "POST", "url": "/advertisers", "body": {"json": {"name": "{{param.name}}"}}},
       "capture": [{"name": "advertiser_id", "subject": "json", "path": "$.id"}]}]},
    {"id": "campaign", "title": "A live campaign", "params": [{"name": "who"}, {"name": "budget", "default": "100"}],
     "setup": [{"block": "advertiser", "args": [{"name": "name", "value": "{{param.who}} \"Co\""}]}],
     "steps": [
       {"id": "draft", "kind": "http", "name": "Draft", "request": {"method": "POST", "url": "/drafts?budget={{param.budget}}"}},
       {"id": "live", "kind": "wait", "name": "Wait for it", "wait": {"step": "draft", "timeout_ms": 1000}}]}
  ],
  "scenarios": [
    {"id": "SC-1", "title": "One", "setup": [{"block": "campaign", "args": [{"name": "who", "value": "Ann"}]}],
     "steps": [{"id": "SC-1.1", "kind": "http", "name": "Read", "request": {"method": "GET", "url": "/campaigns/{{advertiser_id}}"}}]},
    {"id": "SC-2", "title": "Two", "setup": [{"block": "advertiser", "args": [{"name": "name", "value": "A"}]}, {"block": "advertiser", "args": [{"name": "name", "value": "B"}]}],
     "steps": [{"id": "SC-2.1", "kind": "http", "name": "List", "request": {"method": "GET", "url": "/advertisers"}}]}
  ]
}`

func TestExpandBlocks(t *testing.T) {
	p := blockPlan(t, blocksDoc)
	if errs := Check(p); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	got, err := Expand(p)
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(got); len(errs) > 0 {
		t.Fatalf("Check after Expand: %v", errs)
	}
	var ids []string
	for _, st := range got.Scenarios[0].Steps {
		ids = append(ids, st.ID)
	}
	want := "SC-1.campaign.advertiser.make SC-1.campaign.draft SC-1.campaign.live SC-1.1"
	if strings.Join(ids, " ") != want {
		t.Errorf("ids = %v, want %s", ids, want)
	}
	sc := got.Scenarios[0]
	if sc.Steps[0].Name != `Make Ann "Co"` || string(sc.Steps[0].Request.Body.JSON) != `{"name":"Ann \"Co\""}` {
		t.Errorf("params not filled in: %q %s", sc.Steps[0].Name, sc.Steps[0].Request.Body.JSON)
	}
	if sc.Steps[1].Request.URL != "/drafts?budget=100" {
		t.Errorf("default not used: %s", sc.Steps[1].Request.URL)
	}
	if sc.Steps[2].Wait.Step != "SC-1.campaign.draft" {
		t.Errorf("wait not renamed: %s", sc.Steps[2].Wait.Step)
	}
	if sc.Steps[0].Capture[0].Name != "advertiser_id" {
		t.Errorf("capture renamed: %v", sc.Steps[0].Capture)
	}
	if sc.Setup != nil || got.Blocks != nil {
		t.Errorf("blocks left in the expanded plan")
	}
	if len(got.Groups) != 3 || got.Groups[0].Title != "A live campaign" || len(got.Groups[0].Steps) != 3 {
		t.Errorf("groups = %+v", got.Groups)
	}
	if g := got.Groups[2]; g.Steps[0] != "SC-2.advertiser-2.make" {
		t.Errorf("second use of a block not told apart: %+v", g)
	}
	if strings.Contains(p.Scenarios[0].Steps[0].ID, "campaign") {
		t.Errorf("Expand changed the plan it was given")
	}
}

func TestExpandWithoutBlocks(t *testing.T) {
	p := &Plan{Schema: Schema, Title: "t", Scenarios: []Scenario{{ID: "S", Title: "s", Steps: []Step{{ID: "S.1", Kind: KindCLI, Name: "n", CLI: &CLI{Command: "true"}}}}}}
	if got, err := Expand(p); err != nil || got != p {
		t.Errorf("a plan without blocks should come back as is")
	}
}

func TestCheckBlocks(t *testing.T) {
	cases := []struct{ name, edit, path, msg string }{
		{"missing", `"setup": [{"block": "nope"}]`, "$.scenarios[0].setup[0].block", `there is no block "nope"`},
		{"self", `"setup": [{"block": "loop"}]`, "$.blocks[0].setup[0].block", `block "loop" uses itself`},
		{"needs a value", `"setup": [{"block": "named"}]`, "$.scenarios[0].setup[0].args", `needs a value for "name"`},
		{"unknown param", `"setup": [{"block": "named", "args": [{"name": "name", "value": "x"}, {"name": "colour", "value": "red"}]}]`, "$.scenarios[0].setup[0].args[1].name", `has no param "colour"`},
	}
	for _, c := range cases {
		doc := `{"schema": "proofstack.plan/v1", "title": "t",
		  "blocks": [
		    {"id": "loop", "title": "Loop", "setup": [{"block": "loop"}], "steps": [{"id": "a", "kind": "cli", "name": "a", "cli": {"command": "true"}}]},
		    {"id": "named", "title": "Named", "params": [{"name": "name"}], "steps": [{"id": "a", "kind": "cli", "name": "{{param.name}}", "cli": {"command": "true"}}]}
		  ],
		  "scenarios": [{"id": "SC-1", "title": "s", ` + c.edit + `, "steps": [{"id": "SC-1.1", "kind": "cli", "name": "n", "cli": {"command": "true"}}]}]}`
		errs := CheckBlocks(blockPlan(t, doc))
		found := false
		for _, e := range errs {
			if e.Path == c.path && strings.Contains(e.Message, c.msg) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want %s %q in %v", c.name, c.path, c.msg, errs)
		}
	}
}

func TestCheckBlocksCycle(t *testing.T) {
	doc := `{"schema": "proofstack.plan/v1", "title": "t",
	  "blocks": [
	    {"id": "a", "title": "A", "setup": [{"block": "b"}], "steps": [{"id": "x", "kind": "cli", "name": "x", "cli": {"command": "true"}}]},
	    {"id": "b", "title": "B", "setup": [{"block": "a"}], "steps": [{"id": "x", "kind": "cli", "name": "x", "cli": {"command": "true"}}]}
	  ],
	  "scenarios": [{"id": "S", "title": "s", "setup": [{"block": "a"}], "steps": [{"id": "S.1", "kind": "cli", "name": "n", "cli": {"command": "true"}}]}]}`
	p := blockPlan(t, doc)
	errs := CheckBlocks(p)
	if len(errs) != 1 || errs[0].Path != "$.blocks[1].setup[0].block" || !strings.Contains(errs[0].Message, "leads back") {
		t.Fatalf("errs = %v", errs)
	}
	if _, err := Expand(p); err == nil {
		t.Errorf("Expand should refuse a cycle")
	}
}

func TestLines(t *testing.T) {
	doc := []byte("{\n  \"a\": 1,\n  \"b\": [\n    {\"c\": 2},\n    {\n      \"c\": 3\n    }\n  ]\n}\n")
	l := Lines(doc)
	for path, want := range map[string]int{"$": 1, "$.a": 2, "$.b": 3, "$.b[0]": 4, "$.b[0].c": 4, "$.b[1]": 5, "$.b[1].c": 6} {
		if l[path] != want {
			t.Errorf("%s: line %d, want %d", path, l[path], want)
		}
	}
	if n := LineOf(l, "$.b[1].c.missing"); n != 6 {
		t.Errorf("LineOf a missing path = %d, want 6", n)
	}
}

func TestExpandNamesDontCollide(t *testing.T) {
	doc := `{"schema": "proofstack.plan/v1", "title": "t",
	  "blocks": [
	    {"id": "b", "title": "B", "params": [{"name": "x", "default": ""}], "steps": [{"id": "s", "kind": "cli", "name": "s{{param.x}}", "cli": {"command": "true"}}]},
	    {"id": "b-2", "title": "B2", "steps": [{"id": "s", "kind": "cli", "name": "s", "cli": {"command": "true"}}]}
	  ],
	  "scenarios": [{"id": "S", "title": "s", "setup": [{"block": "b"}, {"block": "b"}, {"block": "b-2"}], "steps": [{"id": "S.1", "kind": "cli", "name": "n", "cli": {"command": "true"}}]}]}`
	p := blockPlan(t, doc)
	if errs := Check(p); len(errs) > 0 {
		t.Fatalf("an empty default should count as a default: %v", errs)
	}
	got, err := Expand(p)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, st := range got.Scenarios[0].Steps {
		ids = append(ids, st.ID)
	}
	if strings.Join(ids, " ") != "S.b.s S.b-3.s S.b-2.s S.1" {
		t.Errorf("ids = %v", ids)
	}
}

func TestDefaultCantUseParam(t *testing.T) {
	doc := `{"schema": "proofstack.plan/v1", "title": "t",
	  "blocks": [{"id": "b", "title": "B", "params": [{"name": "x"}, {"name": "y", "default": "{{param.x}}"}], "steps": [{"id": "s", "kind": "cli", "name": "s", "cli": {"command": "true"}}]}],
	  "scenarios": [{"id": "S", "title": "s", "setup": [{"block": "b", "args": [{"name": "x", "value": "1"}]}], "steps": [{"id": "S.1", "kind": "cli", "name": "n", "cli": {"command": "true"}}]}]}`
	errs := CheckBlocks(blockPlan(t, doc))
	if len(errs) != 1 || errs[0].Path != "$.blocks[0].params[1].default" {
		t.Errorf("errs = %v", errs)
	}
}

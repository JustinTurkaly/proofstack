package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExampleModelsAreValid(t *testing.T) {
	files, _ := filepath.Glob("../examples/*/ir/*.json")
	if len(files) < 3 {
		t.Fatalf("want the spec, plan and run examples, found %v", files)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := Validate(b)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, e := range errs {
			t.Errorf("%s: %s", f, e)
		}
	}
}

// A broken plan gets every problem back at once, each with a path and a fix.
func TestValidateReportsEveryError(t *testing.T) {
	doc := `{
	  "schema": "proofstack.plan/v1",
	  "title": "Broken",
	  "target": {"base_ur": "http://x"},
	  "scenarios": [{
	    "id": "SC-1", "title": "One",
	    "steps": [
	      {"id": "SC-1.1", "kind": "htpp", "name": "typo in kind"},
	      {"id": "SC-1.2", "kind": "http", "name": "no request",
	       "expect": [{"subject": "status", "op": "equals"}, {"subject": "header", "op": "exists"}]},
	      {"id": "1bad", "kind": "wait", "name": "bad id", "wait": {"step": "SC-1.1", "timeout_ms": 0}}
	    ]
	  }]
	}`
	errs, err := Validate([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{ // path -> part of the fix
		"$.target.base_ur":                        `did you mean "base_url"`,
		"$.scenarios[0].steps[0].kind":            `did you mean "http"`,
		"$.scenarios[0].steps[1].request":         `add "request"`,
		"$.scenarios[0].steps[1].expect[0].value": `add "value"`,
		"$.scenarios[0].steps[1].expect[1].name":  `add "name"`,
		"$.scenarios[0].steps[2].id":              "starting with a letter",
		"$.scenarios[0].steps[2].wait.timeout_ms": "use 1 or more",
	}
	got := map[string]string{}
	for _, e := range errs {
		if e.Path == "" || e.Message == "" || e.Fix == "" {
			t.Errorf("error without path, message or fix: %+v", e)
		}
		got[e.Path] = e.Fix
	}
	for path, fix := range want {
		if !strings.Contains(got[path], fix) {
			t.Errorf("%s: want fix containing %q, got %q (all: %v)", path, fix, got[path], errs)
		}
	}
}

func TestModelChecks(t *testing.T) {
	cases := []struct{ name, doc, path, fix string }{
		{"duplicate step id", `{"schema":"proofstack.plan/v1","title":"t","scenarios":[{"id":"SC-1","title":"a","steps":[
			{"id":"SC-1.1","kind":"native","name":"a","native":{"format":"hurl","code":"GET x"}},
			{"id":"SC-1.1","kind":"native","name":"b","native":{"format":"hurl","code":"GET y"}}]}]}`,
			"$.scenarios[0].steps[1].id", "its own id"},
		{"wait on a later step", `{"schema":"proofstack.plan/v1","title":"t","scenarios":[{"id":"SC-1","title":"a","steps":[
			{"id":"SC-1.1","kind":"wait","name":"a","wait":{"step":"SC-1.2","timeout_ms":1000}},
			{"id":"SC-1.2","kind":"cli","name":"b","cli":{"command":"true"}}]}]}`,
			"$.scenarios[0].steps[0].wait.step", "step above"},
		{"field for another kind", `{"schema":"proofstack.plan/v1","title":"t","scenarios":[{"id":"SC-1","title":"a","steps":[
			{"id":"SC-1.1","kind":"cli","name":"a","cli":{"command":"true"},"request":{"method":"GET","url":"/"}}]}]}`,
			"$.scenarios[0].steps[0].request", "remove"},
		{"covers a missing requirement", `{"schema":"proofstack.spec/v1","source":{"format":"ears"},
			"requirements":[{"id":"REQ-1","text":"The API shall answer."}],
			"scenarios":[{"id":"SC-1","title":"a","covers":["REQ-9"]}]}`,
			"$.scenarios[0].covers[0]", "existing requirement"},
		{"summary off", `{"schema":"proofstack.run/v1","plan":{"title":"t"},"format":"hurl","started_at":"2026-12-13T19:40:00Z",
			"duration_ms":1,"status":"passed","summary":{"passed":2,"failed":0,"skipped":0,"errored":0},
			"scenarios":[{"id":"SC-1","title":"a","status":"passed","duration_ms":1,"steps":[{"id":"SC-1.1","name":"a","status":"passed","duration_ms":1}]}]}`,
			"$.summary", "count"},
		{"unknown schema", `{"schema":"proofstack.plan/v9"}`, "$.schema", "proofstack.plan/v1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs, err := Validate([]byte(c.doc))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range errs {
				if e.Path == c.path && strings.Contains(e.Fix, c.fix) {
					return
				}
			}
			t.Errorf("want an error at %s with fix containing %q, got %v", c.path, c.fix, errs)
		})
	}
}

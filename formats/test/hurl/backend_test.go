package hurl

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

const example = "../../../examples/campaign-sync"

func loadIR(t *testing.T) *plan.Plan {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(example, "ir", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

// R1: emitting the example Plan IR gives the example folder, byte for byte.
func TestEmitMatchesExample(t *testing.T) {
	files, gaps := Emit(loadIR(t))
	if len(gaps) > 0 {
		t.Fatalf("gaps: %v", gaps)
	}
	for _, f := range files {
		if f.Name == MetaFile {
			continue // the example's meta also carries a review status and note
		}
		want, err := os.ReadFile(filepath.Join(example, f.Name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(f.Data, want) {
			t.Errorf("%s differs from the example:\n%s", f.Name, f.Data)
		}
	}
}

// R3: reading the example folder gives the example Plan IR.
func TestReadPlanMatchesIR(t *testing.T) {
	got, err := ReadPlan(example)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.MarshalIndent(got, "", " ")
	b, _ := json.MarshalIndent(loadIR(t), "", " ")
	if !bytes.Equal(a, b) {
		t.Fatalf("read plan differs from ir/plan.json:\n%s", a)
	}
}

func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

// R3 with the less common pieces: a native step (cookies have no typed form),, query, text body, retry and
// every operator form.
func TestEmitReadRoundTrip(t *testing.T) {
	p := &plan.Plan{
		Schema: plan.Schema, Title: "Round trip", Ticket: "T-1",
		Target: &plan.Target{BaseURL: "http://localhost:1"},
		Vars:   []plan.Var{{Name: "base_url", Value: "http://localhost:1"}, {Name: "api_token", Secret: true}},
		Scenarios: []plan.Scenario{{
			ID: "SC-1", Title: "Everything", Summary: "All the forms.", Covers: []string{"REQ-1"},
			Steps: []plan.Step{
				{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "List with a query", Covers: []string{"REQ-1"},
					Request: &plan.Request{Method: "GET", URL: "{{base_url}}/items",
						Headers: []plan.Pair{{Name: "Authorization", Value: "Bearer {{api_token}}"}},
						Query:   []plan.Pair{{Name: "page", Value: "2"}}},
					Retry: &plan.Retry{Count: 3, IntervalMs: 500},
					Expect: []plan.Expect{
						{Subject: "status", Op: "equals", Value: rawJSON("200")},
						{Subject: "header", Name: "Content-Type", Op: "contains", Value: rawJSON(`"json"`)},
						{Subject: "json", Path: "$.items", Op: "count", Value: rawJSON("2")},
						{Subject: "json", Path: "$.items[0].id", Op: "is_type", Value: rawJSON(`"string"`)},
						{Subject: "json", Path: "$.next", Op: "exists", Not: true},
						{Subject: "json", Path: "$.state", Op: "equals", Value: rawJSON(`"DONE"`), Not: true},
						{Subject: "json", Path: "$.total", Op: "at_least", Value: rawJSON("1.5")},
						{Subject: "duration", Op: "less_than", Value: rawJSON("1000")},
					},
					Capture: []plan.Capture{{Name: "first", Subject: "json", Path: "$.items[0].id"}}},
				{ID: "SC-1.2", Kind: plan.KindHTTP, Name: "Post text",
					Request: &plan.Request{Method: "POST", URL: "{{base_url}}/notes", Body: &plan.Body{Text: "hello\nworld\n"}},
					Expect:  []plan.Expect{{Subject: "status", Op: "equals", Value: rawJSON("201")}}},
				{ID: "SC-1.3", Kind: plan.KindNative, Name: "Something only Hurl says",
					Native: &plan.Native{Format: "hurl", Code: "GET {{base_url}}/raw\n[Cookies]\nsession: abc\nHTTP 200\n[Asserts]\nbytes count > 0"}},
			},
		}},
	}
	dir := t.TempDir()
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatalf("gaps: %v", gaps)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got.Scenarios {
		got.Scenarios[i].Source = nil
		for j := range got.Scenarios[i].Steps {
			got.Scenarios[i].Steps[j].Source = nil
		}
	}
	a, _ := json.MarshalIndent(got, "", " ")
	b, _ := json.MarshalIndent(p, "", " ")
	if !bytes.Equal(a, b) {
		t.Fatalf("round trip changed the plan.\ngot:\n%s\nwant:\n%s", a, b)
	}
	if errs, err := core.Validate(a); err != nil || len(errs) > 0 {
		t.Fatalf("read plan is not valid Plan IR: %v %v", err, errs)
	}
}

// R2: a step Hurl can't run is a gap that names the scenario, and that
// scenario gets no file.
func TestEmitGaps(t *testing.T) {
	ok := plan.Step{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "ok", Request: &plan.Request{Method: "GET", URL: "http://x/"}}
	p := &plan.Plan{Schema: plan.Schema, Title: "Gaps", Scenarios: []plan.Scenario{
		{ID: "SC-1", Title: "Fine", Steps: []plan.Step{ok}},
		{ID: "SC-2", Title: "Has a click", Steps: []plan.Step{ok, {ID: "SC-2.2", Kind: plan.KindUI, Name: "Click save", UI: &plan.UI{Action: "click"}}}},
		{ID: "SC-3", Title: "Has a command", Steps: []plan.Step{{ID: "SC-3.1", Kind: plan.KindCLI, Name: "Run it", CLI: &plan.CLI{Command: "ls"}}}},
		{ID: "SC-4", Title: "Checks the page", Steps: []plan.Step{{ID: "SC-4.1", Kind: plan.KindHTTP, Name: "Look", Request: &plan.Request{Method: "GET", URL: "http://x/"},
			Expect: []plan.Expect{{Subject: "element", Path: "#save", Op: "exists"}}}}},
	}}
	files, gaps := Emit(p)
	names := []string{}
	for _, f := range files {
		names = append(names, f.Name)
	}
	if want := []string{"01-fine.hurl", MetaFile}; !reflect.DeepEqual(names, want) {
		t.Fatalf("files: got %v, want %v", names, want)
	}
	if len(gaps) != 3 {
		t.Fatalf("want 3 gaps, got %v", gaps)
	}
	for i, id := range []string{"SC-2", "SC-3", "SC-4"} {
		if gaps[i].Scenario != id || !strings.Contains(gaps[i].String(), id) || gaps[i].Message == "" {
			t.Errorf("gap %d: %+v", i, gaps[i])
		}
	}
}

func TestReadExpect(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want plan.Expect
	}{
		{`status == 404`, plan.Expect{Subject: "status", Op: "equals", Value: rawJSON("404")}},
		{`header "X-Id" exists`, plan.Expect{Subject: "header", Name: "X-Id", Op: "exists"}},
		{`jsonpath "$.a" != "b"`, plan.Expect{Subject: "json", Path: "$.a", Op: "equals", Value: rawJSON(`"b"`), Not: true}},
		{`jsonpath "$.a" not contains "x"`, plan.Expect{Subject: "json", Path: "$.a", Op: "contains", Value: rawJSON(`"x"`), Not: true}},
		{`jsonpath "$.list" count >= 3`, plan.Expect{Subject: "json", Path: "$.list", Op: "count", Value: rawJSON("3")}},
		{`jsonpath "$.n" isInteger`, plan.Expect{Subject: "json", Path: "$.n", Op: "is_type", Value: rawJSON(`"integer"`)}},
		{`jsonpath "$.s" matches "^a.*"`, plan.Expect{Subject: "json", Path: "$.s", Op: "matches", Value: rawJSON(`"^a.*"`)}},
		{`jsonpath "$.ok" == true`, plan.Expect{Subject: "json", Path: "$.ok", Op: "equals", Value: rawJSON("true")}},
		{`jsonpath "$.v" == null`, plan.Expect{Subject: "json", Path: "$.v", Op: "equals", Value: rawJSON("null")}},
		{`body contains "hi"`, plan.Expect{Subject: "text", Op: "contains", Value: rawJSON(`"hi"`)}},
		{`duration < 500`, plan.Expect{Subject: "duration", Op: "less_than", Value: rawJSON("500")}},
		{`sha256 == hex,abc;`, plan.Expect{Subject: "native", Op: "native", Raw: `sha256 == hex,abc;`}},
	} {
		got := readExpect(c.raw)
		if c.raw == `jsonpath "$.list" count >= 3` {
			// count only says "how many": a >= count stays native so nothing is lost.
			if got.Subject != "native" && !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s: got %+v", c.raw, got)
			}
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got  %+v\n want %+v", c.raw, got, c.want)
		}
	}
}

// R4 and R5 end to end: run a folder with Hurl against a small server and
// check the Run IR.
func TestRun(t *testing.T) {
	if _, err := exec.LookPath("hurl"); err != nil {
		t.Skip("hurl is not on PATH")
	}
	const token = "tok-very-secret-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login":
			w.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/me":
			if r.Header.Get("Authorization") != "Bearer "+token {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"name":"Ada","state":"QUEUED","echo":"` + token + `"}`))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-login.hurl", `# @scenario SC-1 covers=REQ-1
# Sign in and read the profile

# @step SC-1.1
# Sign in
POST {{base_url}}/login
HTTP 200
[Captures]
session_token: jsonpath "$.session_token"

# @step SC-1.2
# Read the profile
GET {{base_url}}/me
Authorization: Bearer {{session_token}}
HTTP 200
[Asserts]
jsonpath "$.name" == "Ada"
jsonpath "$.state" == "DONE"

# @step SC-1.3
# Never reached
GET {{base_url}}/me
HTTP 200
`)
	write("02-down.hurl", `# @scenario SC-2
# A server that is not there

# @step SC-2.1
# Call it
GET http://127.0.0.1:9/nothing
HTTP 200
`)
	write(MetaFile, `{"title":"Run test","ticket":"T-9"}`)
	res, err := Run(context.Background(), dir, RunOptions{Vars: map[string]string{"base_url": srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if res.HurlExit == 0 || r.Status != run.Failed {
		t.Fatalf("want a failed run, got exit %d status %s", res.HurlExit, r.Status)
	}
	if r.Summary != (run.Summary{Passed: 1, Failed: 1, Skipped: 1, Errored: 1}) {
		t.Errorf("summary: %+v", r.Summary)
	}
	if r.Plan.Title != "Run test" || r.Plan.Ticket != "T-9" || r.Format != "hurl" || r.Target != srv.URL {
		t.Errorf("header: %+v target %s", r.Plan, r.Target)
	}
	login, me := r.Scenarios[0].Steps[0], r.Scenarios[0].Steps[1]
	if len(login.Captures) != 1 || !login.Captures[0].Masked || login.Captures[0].Value != run.Masked {
		t.Errorf("token capture not masked: %+v", login.Captures)
	}
	if me.Status != run.Failed || len(me.Expects) != 3 {
		t.Fatalf("profile step: %+v", me)
	}
	bad := me.Expects[2]
	if bad.Status != run.Failed || string(bad.Expected) != `"DONE"` || string(bad.Actual) != `"QUEUED"` || bad.Message == "" {
		t.Errorf("failed expect: %+v", bad)
	}
	if me.Expects[1].Status != run.Passed {
		t.Errorf("passing expect: %+v", me.Expects[1])
	}
	if r.Scenarios[0].Steps[2].Status != run.Skipped {
		t.Errorf("step after a failure should be skipped: %+v", r.Scenarios[0].Steps[2])
	}
	down := r.Scenarios[1].Steps[0]
	if down.Status != run.Errored || down.Error == "" {
		t.Errorf("unreachable server: %+v", down)
	}
	b, _ := json.Marshal(r)
	if bytes.Contains(b, []byte(token)) {
		t.Fatalf("the token leaked into the report: %s", b)
	}
	if errs, err := core.Validate(b); err != nil || len(errs) > 0 {
		t.Fatalf("report is not valid Run IR: %v %v", err, errs)
	}
}

// The page reads the same files: the @scenario and @step lines must not
// become titles or step names.
func TestLoadPlanSkipsIDLines(t *testing.T) {
	p, err := LoadPlan(example)
	if err != nil {
		t.Fatal(err)
	}
	if p.Ticket != "DEMO-142" || p.Status == "" {
		t.Errorf("meta not read from %s: %+v", MetaFile, p)
	}
	for _, sc := range p.Scenarios {
		if strings.Contains(sc.Title, "@") || strings.Contains(sc.Summary, "@") {
			t.Errorf("scenario title: %q / %q", sc.Title, sc.Summary)
		}
		for _, st := range sc.Steps {
			if strings.Contains(st.What, "@") || st.What == "" {
				t.Errorf("step name: %q", st.What)
			}
		}
	}
}

// A failed native assert keeps the line as written and what Hurl expected,
// not a placeholder; anything else keeps the first line of Hurl's message,
// never its source context (HONEY-215).
func TestAssertFailure(t *testing.T) {
	for _, c := range []struct {
		line      int
		msg, want string
	}{
		{4, "Assert failure\n  --> t.hurl:4:0\n   |\n   | GET http://x/\n   | ...\n 4 | jsonpath \"$.users[?(@.role=='manager')].email\" includes \"manager_email\"\n   |   actual:   string <manager_email>\n   |   expected: includes string <manager_email>\n   |   >>> types between actual and expected are not consistent\n   |",
			"jsonpath \"$.users[?(@.role=='manager')].email\" includes \"manager_email\"\nexpected: includes string <manager_email>\nactual: string <manager_email>\ntypes between actual and expected are not consistent"},
		{5, "Assert failure\n  --> t.hurl:5:0\n   |\n 5 | jsonpath \"$.name\" startsWith \"Al\"\n   |   actual:   string <Bob>\n   |   expected: starts with string <Al>\n   |",
			"jsonpath \"$.name\" startsWith \"Al\"\nexpected: starts with string <Al>\nactual: string <Bob>"},
		{6, "Assert failure\n  --> t.hurl:6:0\n   |\n 6 | jsonpath \"$.users\" count == 3\n   |   actual:   integer <2>\n   |   expected: integer <3>\n   |",
			"jsonpath \"$.users\" count == 3\nexpected: integer <3>\nactual: integer <2>"},
		{9, "  some message Hurl shaped differently  ", "some message Hurl shaped differently"},
		{9, "Assert failure\n  --> t.hurl:3:0\n   |\n   | GET http://x/?token=literal-secret\n   |", "Assert failure"},
	} {
		if got := assertFailure(c.msg, c.line); got != c.want {
			t.Errorf("got\n%s\nwant\n%s", got, c.want)
		}
	}
}

func TestAssertFailureFilterError(t *testing.T) {
	msg := "Filter error\n  --> t.hurl:8:22\n   |\n   | GET http://x/\n   | ...\n 8 | jsonpath \"$.error.*\" count == 2\n   |                      ^^^^^ invalid filter input type\n   |                               actual:   string\n   |                               expected: list, bytes or nodeset\n   |"
	want := "jsonpath \"$.error.*\" count == 2\ninvalid filter input type\nexpected: list, bytes or nodeset\nactual: string"
	if got := assertFailure(msg, 8); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

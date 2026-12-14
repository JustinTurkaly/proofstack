package curl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

const example = "../../../examples/campaign-sync"

func raw(s string) json.RawMessage { return json.RawMessage(s) }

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

func write(t *testing.T, dir string, files []File) {
	t.Helper()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func stripSources(p *plan.Plan) {
	for i := range p.Scenarios {
		p.Scenarios[i].Source = nil
		for j := range p.Scenarios[i].Steps {
			p.Scenarios[i].Steps[j].Source = nil
		}
	}
}

// R1: emitting the example plan gives the example curl folder, byte for byte.
func TestEmitMatchesExample(t *testing.T) {
	files, gaps := Emit(loadIR(t))
	if len(gaps) > 0 {
		t.Fatalf("gaps: %v", gaps)
	}
	for _, f := range files {
		want, err := os.ReadFile(filepath.Join(example, "curl", f.Name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(f.Data, want) {
			t.Errorf("%s differs from examples/campaign-sync/curl; run proofstack emit --to curl again:\n%s", f.Name, f.Data)
		}
	}
}

// richPlan uses every kind of step and check the curl back end can write.
func richPlan() *plan.Plan {
	return &plan.Plan{
		Schema: plan.Schema, Title: "Rich", Ticket: "T-1",
		Vars: []plan.Var{{Name: "base_url", Value: "http://x"}, {Name: "token", Secret: true}},
		Scenarios: []plan.Scenario{{
			ID: "SC-1", Title: "Every check", Summary: "One of each.", Covers: []string{"REQ-1"},
			Steps: []plan.Step{
				{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "Create it's thing", Covers: []string{"REQ-1"},
					Request: &plan.Request{Method: "POST", URL: "{{base_url}}/items",
						Headers: []plan.Pair{{Name: "Authorization", Value: "Bearer {{token}}"}},
						Query:   []plan.Pair{{Name: "dry run", Value: "a&b"}},
						Body:    &plan.Body{JSON: raw(`{"name": "it's", "n": 2}`)}},
					Expect: []plan.Expect{
						{Subject: "status", Op: "equals", Value: raw(`201`)},
						{Subject: "header", Name: "Location", Op: "starts_with", Value: raw(`"/items/"`)},
						{Subject: "json", Path: "$.tags[*]", Op: "count", Value: raw(`2`)},
						{Subject: "json", Path: "$['odd key'][0]", Op: "is_type", Value: raw(`"integer"`)},
						{Subject: "json", Path: "$.id", Op: "matches", Value: raw(`"^it_"`), Not: true},
						{Subject: "text", Op: "contains", Value: raw(`"name"`)},
						{Subject: "duration", Op: "less_than", Value: raw(`5000`)},
					},
					Capture: []plan.Capture{{Name: "id", Subject: "json", Path: "$.id"}, {Name: "loc", Subject: "header", Path: "Location"}},
					Retry:   &plan.Retry{Count: 2, IntervalMs: 10}},
				{ID: "SC-1.2", Kind: plan.KindHTTP, Name: "Send text",
					Request: &plan.Request{Method: "PUT", URL: "{{base_url}}/items/{{id}}", Body: &plan.Body{Text: "line one\nline two"}},
					Expect:  []plan.Expect{{Subject: "status", Op: "at_least", Value: raw(`200`)}}},
				{ID: "SC-1.3", Kind: plan.KindWait, Name: "Wait until ready",
					Wait:   &plan.Wait{Step: "SC-1.2", TimeoutMs: 3000, IntervalMs: 100},
					Expect: []plan.Expect{{Subject: "json", Path: "$.ready", Op: "equals", Value: raw(`true`)}}},
				{ID: "SC-1.4", Kind: plan.KindNative, Name: "Anything bash can do",
					Native: &plan.Native{Format: "curl", Code: "ps_request GET '{{base_url}}/ping'\nps_expect status '' equals 200"}},
			},
		}},
	}
}

// R2: reading emitted scripts back gives the plan that was emitted.
func TestRoundTrip(t *testing.T) {
	for name, p := range map[string]*plan.Plan{"example": loadIR(t), "rich": richPlan()} {
		t.Run(name, func(t *testing.T) {
			files, gaps := Emit(p)
			if len(gaps) > 0 {
				t.Fatalf("gaps: %v", gaps)
			}
			dir := t.TempDir()
			write(t, dir, files)
			got, err := ReadPlan(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, sc := range got.Scenarios {
				if sc.Source == nil || !strings.HasSuffix(sc.Source.File, ".sh") || sc.Steps[0].Source.Line <= sc.Source.Line {
					t.Errorf("%s: sources should point into the script: %+v", sc.ID, sc.Source)
				}
			}
			stripSources(got)
			stripSources(p)
			a, _ := json.MarshalIndent(got, "", " ")
			b, _ := json.MarshalIndent(p, "", " ")
			if !bytes.Equal(a, b) {
				t.Fatalf("round trip changed the plan.\ngot:\n%s\nwant:\n%s", a, b)
			}
			if errs, err := core.Validate(a); err != nil || len(errs) > 0 {
				t.Fatalf("read plan is not valid Plan IR: %v %v", err, errs)
			}
		})
	}
}

// A script changed by hand no longer says what runs, so reading it fails.
func TestReadRefusesEditedScript(t *testing.T) {
	files, _ := Emit(loadIR(t))
	dir := t.TempDir()
	write(t, dir, files)
	f := filepath.Join(dir, files[0].Name)
	b, _ := os.ReadFile(f)
	os.WriteFile(f, bytes.Replace(b, []byte("equals '202'"), []byte("equals '200'"), 1), 0o644)
	if _, err := ReadPlan(dir); !errors.Is(err, ErrEdited) {
		t.Fatalf("want ErrEdited, got %v", err)
	}
	if _, err := ReadPlan(t.TempDir()); !errors.Is(err, ErrNoTests) {
		t.Fatalf("want ErrNoTests, got %v", err)
	}
}

// R5: what curl can't express is a gap naming the scenario and step, and
// that scenario gets no script.
func TestEmitGaps(t *testing.T) {
	p := &plan.Plan{Schema: plan.Schema, Title: "G", Scenarios: []plan.Scenario{
		{ID: "SC-1", Title: "UI", Steps: []plan.Step{{ID: "SC-1.1", Kind: plan.KindUI, Name: "Click", UI: &plan.UI{Action: "click"}}}},
		{ID: "SC-2", Title: "Hurl code", Steps: []plan.Step{{ID: "SC-2.1", Kind: plan.KindNative, Name: "n", Native: &plan.Native{Format: "hurl", Code: "GET x"}}}},
		{ID: "SC-3", Title: "Checks", Steps: []plan.Step{{ID: "SC-3.1", Kind: plan.KindHTTP, Name: "r", Request: &plan.Request{Method: "GET", URL: "x"},
			Expect: []plan.Expect{
				{Subject: "json", Path: "$..id", Op: "exists"},
				{Subject: "json", Path: "$.a[?(@.b)]", Op: "exists"},
				{Subject: "element", Path: "#x", Op: "exists"},
				{Subject: "status", Op: "is_type", Value: raw(`"date"`)},
				{Subject: "native", Op: "native", Raw: "xpath \"//a\" exists"},
			}}}},
		{ID: "SC-4", Title: "Fine", Steps: []plan.Step{{ID: "SC-4.1", Kind: plan.KindHTTP, Name: "ok", Request: &plan.Request{Method: "GET", URL: "x"}}}},
	}}
	files, gaps := Emit(p)
	byStep := map[string]int{}
	for _, g := range gaps {
		byStep[g.Step]++
		if g.Scenario == "" || g.Message == "" {
			t.Errorf("gap without a scenario or message: %+v", g)
		}
	}
	if byStep["SC-1.1"] != 1 || byStep["SC-2.1"] != 1 || byStep["SC-3.1"] != 5 || byStep["SC-4.1"] != 0 {
		t.Errorf("gaps by step: %v\n%v", byStep, gaps)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "04-fine.sh,proofstack.sh,proofstack.json" {
		t.Errorf("files: %v", names)
	}
}

func TestJQPath(t *testing.T) {
	for in, want := range map[string]string{
		"$":                ".",
		"$.a.b":            ".a.b",
		"$.a[0]":           ".a[0]",
		"$[0].a":           ".[0].a",
		"$.a[-1]":          ".a[-1]",
		"$['a b'].c":       `.["a b"].c`,
		`$["x"]`:           `.["x"]`,
		"$.kebab-case":     `.["kebab-case"]`,
		"$.items[*].id":    "[.items[]?.id]",
		"$.items.*":        "[.items[]?]",
		"$['it\\'s']":      `.["it's"]`,
		"$['a\x01b']":      `.["a\u0001b"]`,
		"$..id":            "",
		"$.a[?(@.b == 1)]": "",
		"$.a[0:2]":         "",
		"a.b":              "",
		"$.a b":            "",
	} {
		got, ok := jqPath(in)
		if want == "" {
			if ok {
				t.Errorf("jqPath(%q) = %q, want a gap", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("jqPath(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

// R3: running the scripts writes one JSON line per step, which become Run
// IR with each check's expected and actual value, and secrets masked.
func TestRun(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	const token = "tok-very-secret-123"
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login":
			w.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/me":
			if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Query().Get("q") != "a b&c" {
				w.WriteHeader(401)
				return
			}
			w.Header().Set("X-Request-Id", "req-1")
			w.Write([]byte(`{"name":"Ada","state":"QUEUED","tags":["a","b"],"echo":"` + token + `"}`))
		case "/job":
			polls++
			state := "PENDING"
			if polls >= 3 {
				state = "DONE"
			}
			w.Write([]byte(`{"state":"` + state + `"}`))
		}
	}))
	defer srv.Close()

	get := func(url string) *plan.Request { return &plan.Request{Method: "GET", URL: "{{base_url}}" + url} }
	p := &plan.Plan{Schema: plan.Schema, Title: "Run", Vars: []plan.Var{{Name: "base_url", Value: srv.URL}, {Name: "who", Value: "Ada"}},
		Scenarios: []plan.Scenario{
			{ID: "SC-1", Title: "Sign in and read the profile", Steps: []plan.Step{
				{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "Sign in", Request: &plan.Request{Method: "POST", URL: "{{base_url}}/login"},
					Expect:  []plan.Expect{{Subject: "status", Op: "equals", Value: raw(`200`)}},
					Capture: []plan.Capture{{Name: "session_token", Subject: "json", Path: "$.session_token"}}},
				{ID: "SC-1.2", Kind: plan.KindHTTP, Name: "Read the profile",
					Request: &plan.Request{Method: "GET", URL: "{{base_url}}/me", Headers: []plan.Pair{{Name: "Authorization", Value: "Bearer {{session_token}}"}},
						Query: []plan.Pair{{Name: "q", Value: "a b&c"}}},
					Expect: []plan.Expect{
						{Subject: "json", Path: "$.name", Op: "equals", Value: raw(`"{{who}}"`)},
						{Subject: "json", Path: "$.tags", Op: "count", Value: raw(`2`)},
						{Subject: "header", Name: "x-request-id", Op: "equals", Value: raw(`"req-1"`)},
						{Subject: "json", Path: "$.state", Op: "equals", Value: raw(`"DONE"`)},
						{Subject: "json", Path: "$.state", Op: "equals", Value: raw(`"DONE"`), Not: true},
					}},
				{ID: "SC-1.3", Kind: plan.KindHTTP, Name: "Never reached", Request: get("/me")},
			}},
			{ID: "SC-2", Title: "Wait for a job", Steps: []plan.Step{
				{ID: "SC-2.1", Kind: plan.KindHTTP, Name: "Start", Request: get("/job"),
					Expect: []plan.Expect{{Subject: "json", Path: "$.state", Op: "equals", Value: raw(`"PENDING"`)}}},
				{ID: "SC-2.2", Kind: plan.KindWait, Name: "Until done", Wait: &plan.Wait{Step: "SC-2.1", TimeoutMs: 2000, IntervalMs: 50},
					Expect: []plan.Expect{{Subject: "json", Path: "$.state", Op: "equals", Value: raw(`"DONE"`)}}},
			}},
			{ID: "SC-3", Title: "A server that is not there", Steps: []plan.Step{
				{ID: "SC-3.1", Kind: plan.KindHTTP, Name: "Call it", Request: &plan.Request{Method: "GET", URL: "http://127.0.0.1:1/x"},
					Expect: []plan.Expect{{Subject: "status", Op: "equals", Value: raw(`200`)}}},
			}},
			{ID: "SC-4", Title: "A variable nobody set", Steps: []plan.Step{
				{ID: "SC-4.1", Kind: plan.KindHTTP, Name: "Call it", Request: get("/{{missing}}")},
			}},
		}}
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	write(t, dir, files)
	res, err := Run(context.Background(), dir, RunOptions{Commit: "abc123"})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if errs := run.Check(r); len(errs) > 0 {
		t.Fatalf("not valid Run IR: %v", errs)
	}
	b, _ := json.MarshalIndent(r, "", " ")
	if bytes.Contains(b, []byte(token)) {
		t.Fatalf("the captured secret leaked into the run:\n%s", b)
	}
	if r.Format != "curl" || r.Commit != "abc123" || r.Target != srv.URL || r.Plan.Hash != plan.Hash(res.Plan) {
		t.Errorf("report header: %+v", r)
	}
	if r.Status != run.Failed || r.Summary != (run.Summary{Passed: 3, Failed: 1, Skipped: 1, Errored: 2}) {
		t.Errorf("status %s, summary %+v", r.Status, r.Summary)
	}
	step := func(sc, st int) run.Step { return r.Scenarios[sc].Steps[st] }
	if c := step(0, 0).Captures; len(c) != 1 || c[0].Value != run.Masked || !c[0].Masked {
		t.Errorf("secret capture: %+v", c)
	}
	s := step(0, 1)
	wantStatus := []string{run.Passed, run.Passed, run.Passed, run.Failed, run.Passed}
	for i, e := range s.Expects {
		if e.Status != wantStatus[i] {
			t.Errorf("SC-1.2 check %d: %s, want %s", i, e.Status, wantStatus[i])
		}
	}
	if e := s.Expects[3]; string(e.Expected) != `"DONE"` || string(e.Actual) != `"QUEUED"` || e.Path != "$.state" {
		t.Errorf("failed check: %+v", e)
	}
	if s.Response == nil || s.Response.Status != 200 || !strings.Contains(s.Response.Body, run.Masked) {
		t.Errorf("response: %+v", s.Response)
	}
	if step(0, 2).Status != run.Skipped {
		t.Errorf("a step after a failure should be skipped")
	}
	if w := step(1, 1); w.Status != run.Passed || w.Tries < 2 {
		t.Errorf("wait step: %+v", w)
	}
	if e := step(2, 0); e.Status != run.Errored || !strings.Contains(e.Error, "curl") || e.Expects[0].Status != run.Skipped {
		t.Errorf("unreachable server: %+v", e)
	}
	if e := step(3, 0); e.Status != run.Errored || e.Error != "variable missing is not set" {
		t.Errorf("missing variable: %q", e.Error)
	}
}

// TestRunEdges covers what the review of PR 16 found: HEAD requests, a
// masked number in a failing check, a script that exits early, a capture
// too big for a command line, a default retry pause and a helper script
// that is not a test.
func TestRunEdges(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	big := strings.Repeat("x", 200_000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Kind", r.Method)
		switch r.URL.Path {
		case "/pin":
			w.Write([]byte(`{"pin":4242}`))
		case "/big":
			w.Write([]byte(`{"blob":"` + big + `"}`))
		default:
			w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()
	get := func(url string) *plan.Request { return &plan.Request{Method: "GET", URL: "{{base_url}}" + url} }
	ok := []plan.Expect{{Subject: "status", Op: "equals", Value: raw(`200`)}}
	p := &plan.Plan{Schema: plan.Schema, Title: "Edges",
		Vars: []plan.Var{{Name: "base_url", Value: srv.URL}, {Name: "api_key", Secret: true}},
		Scenarios: []plan.Scenario{
			{ID: "SC-1", Title: "HEAD", Steps: []plan.Step{
				{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "Head it", Request: &plan.Request{Method: "HEAD", URL: "{{base_url}}/x"},
					Expect: []plan.Expect{{Subject: "status", Op: "equals", Value: raw(`200`)},
						{Subject: "header", Name: "X-Kind", Op: "equals", Value: raw(`"HEAD"`)}}},
			}},
			{ID: "SC-2", Title: "A secret number", Steps: []plan.Step{
				{ID: "SC-2.1", Kind: plan.KindHTTP, Name: "Read the pin", Request: get("/pin"),
					Expect: []plan.Expect{{Subject: "json", Path: "$.pin", Op: "equals", Value: raw(`1`)}}},
			}},
			{ID: "SC-3", Title: "Exits early", Steps: []plan.Step{
				{ID: "SC-3.1", Kind: plan.KindNative, Name: "Quit", Native: &plan.Native{Format: "curl", Code: "exit 0"}},
				{ID: "SC-3.2", Kind: plan.KindHTTP, Name: "Never reached", Request: get("/x"), Expect: ok},
			}},
			{ID: "SC-4", Title: "Big capture", Steps: []plan.Step{
				{ID: "SC-4.1", Kind: plan.KindHTTP, Name: "Get the blob", Request: get("/big"),
					Capture: []plan.Capture{{Name: "blob", Subject: "json", Path: "$.blob"}}},
				{ID: "SC-4.2", Kind: plan.KindHTTP, Name: "Carry on", Request: get("/x"), Expect: ok},
			}},
		}}
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	write(t, dir, files)
	os.WriteFile(filepath.Join(dir, "seed.sh"), []byte("#!/bin/sh\necho seeding\n"), 0o755)
	res, err := Run(context.Background(), dir, RunOptions{Vars: map[string]string{"api_key": "4242"}})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("the masked run is not valid JSON: %v", err)
	}
	if bytes.Contains(b, []byte("4242")) {
		t.Errorf("the secret number leaked:\n%s", b)
	}
	if len(r.Scenarios) != 4 {
		t.Fatalf("seed.sh should not count as a test: %d scenarios", len(r.Scenarios))
	}
	status := func(sc, st int) string { return r.Scenarios[sc].Steps[st].Status }
	if s := status(0, 0); s != run.Passed {
		t.Errorf("HEAD step: %s %s", s, r.Scenarios[0].Steps[0].Error)
	}
	if s := status(1, 0); s != run.Failed {
		t.Errorf("secret number step: %s", s)
	}
	if status(2, 0) != run.Errored || status(2, 1) != run.Skipped || r.Scenarios[2].Status == run.Passed {
		t.Errorf("a script that exits early must not pass: %+v", r.Scenarios[2])
	}
	if status(3, 0) != run.Passed || status(3, 1) != run.Passed {
		t.Errorf("big capture: %+v", r.Scenarios[3].Steps)
	}

	retry := &plan.Plan{Schema: plan.Schema, Title: "R", Scenarios: []plan.Scenario{{ID: "SC-1", Title: "t", Steps: []plan.Step{
		{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "n", Request: get("/x"), Retry: &plan.Retry{Count: 3}}}}}}
	files, _ = Emit(retry)
	if !bytes.Contains(files[0].Data, []byte("ps_run step_1 'SC-1.1' 3 1000 ")) {
		t.Errorf("a retry with no interval should wait 1000 ms:\n%s", files[0].Data)
	}
}

// Cookies carry from step to step within a scenario, as Hurl does within a
// file, and every scenario starts with an empty jar (HONEY-230).
func TestRunCookies(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "s-1", Path: "/", HttpOnly: true})
		case "/me":
			if c, err := r.Cookie("sid"); err != nil || c.Value != "s-1" {
				w.WriteHeader(401)
			}
		}
	}))
	defer srv.Close()
	status := func(n int) []plan.Expect {
		return []plan.Expect{{Subject: "status", Op: "equals", Value: raw(fmt.Sprint(n))}}
	}
	get := func(id, url string, want int) plan.Step {
		return plan.Step{ID: id, Kind: plan.KindHTTP, Name: url, Request: &plan.Request{Method: "GET", URL: "{{base_url}}" + url}, Expect: status(want)}
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "Cookies", Vars: []plan.Var{{Name: "base_url", Value: srv.URL}},
		Scenarios: []plan.Scenario{
			{ID: "SC-1", Title: "Sign in, then the cookie alone works", Steps: []plan.Step{get("SC-1.1", "/login", 200), get("SC-1.2", "/me", 200)}},
			{ID: "SC-2", Title: "A new scenario has no cookie", Steps: []plan.Step{get("SC-2.1", "/me", 401)}},
		}}
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	write(t, dir, files)
	res, err := Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Report; r.Status != run.Passed {
		b, _ := json.MarshalIndent(r.Scenarios, "", " ")
		t.Fatalf("status %s:\n%s", r.Status, b)
	}
}

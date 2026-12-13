package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

const example = "../../examples/campaign-sync"

// call runs the CLI in-process and returns its exit code and output.
func call(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := cli(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// copyExample copies the example test folder to a temp folder.
func copyExample(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(example)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(example, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func approve(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, hurl.MetaFile)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["status"] = "Approved · v3"
	b, _ = json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeRun saves a Run IR for the folder's current tests. Each step passes
// unless its id is in failing.
func writeRun(t *testing.T, dir, hash string, failing ...string) {
	t.Helper()
	p, err := hurl.ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" {
		hash = hurl.PlanHash(p)
	}
	r := run.Report{Schema: run.Schema, Plan: run.PlanRef{Title: p.Title, Hash: hash}, Format: "hurl",
		StartedAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC), Status: run.Passed}
	for _, sc := range p.Scenarios {
		rs := run.Scenario{ID: sc.ID, Title: sc.Title, Status: run.Passed}
		for _, st := range sc.Steps {
			s := run.Step{ID: st.ID, Name: st.Name, Status: run.Passed}
			if contains(failing, st.ID) {
				s.Status, rs.Status, r.Status = run.Failed, run.Failed, run.Failed
				s.Expects = []run.ExpectResult{{Subject: "status", Op: "equals", Expected: json.RawMessage("200"), Actual: json.RawMessage("500"), Status: run.Failed}}
				r.Summary.Failed++
			} else {
				r.Summary.Passed++
			}
			rs.Steps = append(rs.Steps, s)
		}
		r.Scenarios = append(r.Scenarios, rs)
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	if err := os.MkdirAll(filepath.Join(dir, ".proofstack"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runFile(dir), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// oneJSON checks that s is exactly one JSON document and decodes it.
func oneJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		t.Fatalf("more than one JSON document on stdout:\n%s", s)
	}
	m, _ := v.(map[string]any)
	return m
}

// R1, R2: with --json every command prints one JSON document, errors included.
func TestJSONEveryCommand(t *testing.T) {
	dir := copyExample(t)
	approve(t, dir)
	writeRun(t, dir, "", "SC-1.2")
	tmp := t.TempDir()
	planJSON := filepath.Join(tmp, "plan.json")
	if code, out, _ := call("read", dir); code != 0 {
		t.Fatalf("read exited %d", code)
	} else if err := os.WriteFile(planJSON, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	specJSON := filepath.Join(tmp, "spec.json")
	if code, out, _ := call("--json", "spec", "read", filepath.Join(dir, "spec.feature")); code != 0 {
		t.Fatalf("spec read exited %d", code)
	} else if err := os.WriteFile(specJSON, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	badFeature := filepath.Join(tmp, "bad.feature")
	if err := os.WriteFile(badFeature, []byte("Feature: x\n  Scenario: a\n    Given b\n  junk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"help"}, 0},
		{[]string{"status", dir}, 0},
		{[]string{"show", "REQ-1", dir}, 0},
		{[]string{"show", "SC-1", dir}, 0},
		{[]string{"show", "SC-1.2", dir}, 0},
		{[]string{"spec", "read", "--strict", filepath.Join(dir, "spec.md")}, 0},
		{[]string{"spec", "read", "--strict", filepath.Join(dir, "spec.feature")}, 0},
		{[]string{"spec", "write", "--to", "gherkin", specJSON}, 0},
		{[]string{"coverage", "--spec", filepath.Join(dir, "spec.feature"), "--run", runFile(dir), dir}, 0},
		{[]string{"read", dir}, 0},
		{[]string{"emit", "-o", filepath.Join(tmp, "out"), planJSON}, 0},
		{[]string{"plan", "-o", filepath.Join(tmp, "plan.html"), dir}, 0},
		{[]string{"json", dir}, 0},
		{[]string{"validate", planJSON}, 0},
		{[]string{"schema", "plan"}, 0},
		{[]string{"guide"}, 0},
		{[]string{"lint", dir}, 0},
		{[]string{"lint", tmp}, 2},
		{[]string{"mcp"}, 2},
		{[]string{"evidence", "-o", filepath.Join(tmp, "evidence.html"), "--plan", dir, runFile(dir)}, 0},
		{[]string{"publish", "--site", filepath.Join(tmp, "site"), "--ticket", "DEMO-142", filepath.Join(tmp, "plan.html"), filepath.Join(tmp, "evidence.html")}, 0},
		{[]string{"coverage", "--run", runFile(dir), dir}, 0},
		{[]string{"coverage", "--spec", filepath.Join(dir, "spec.md"), "--plan", dir}, 0},
		{[]string{"coverage", "--plan", dir, dir}, 2},
		{[]string{"coverage", "--spec", filepath.Join(tmp, "missing.md"), dir}, 2},
		// errors
		{[]string{"evidence", planJSON}, 2},
		{[]string{}, 2},
		{[]string{"nope"}, 2},
		{[]string{"show", "REQ-99", dir}, 2},
		{[]string{"status", filepath.Join(tmp, "missing")}, 2},
		{[]string{"emit", "-o", filepath.Join(tmp, "x"), filepath.Join(dir, "spec.md")}, 2},
		{[]string{"validate", filepath.Join(dir, "spec.md")}, 2},
		{[]string{"spec", "read", badFeature}, 2},
		{[]string{"spec", "read", "--from", "rst", badFeature}, 2},
		{[]string{"conformance"}, 2},
		{[]string{"publish"}, 2},
		{[]string{"publish", planJSON}, 2},
		{[]string{"conformance", "--format", "playwright"}, 2},
	}
	for _, c := range cases {
		args := append([]string{"--json"}, c.args...)
		code, out, _ := call(args...)
		if code != c.code {
			t.Errorf("%v: exit %d, want %d\n%s", c.args, code, c.code, out)
			continue
		}
		doc := oneJSON(t, out)
		if c.code == 2 {
			e, _ := doc["error"].(map[string]any)
			if e == nil && doc["valid"] == nil {
				t.Errorf("%v: no error document:\n%s", c.args, out)
			}
			if e != nil && (e["message"] == "" || e["fix"] == nil || e["fix"] == "") {
				t.Errorf("%v: error without a message and a fix:\n%s", c.args, out)
			}
		}
	}
}

// R3: status names the stage and the next command.
func TestStatusStages(t *testing.T) {
	stage := func(dir string) (string, string) {
		t.Helper()
		code, out, _ := call("--json", "status", dir)
		if code != 0 {
			t.Fatalf("status exited %d: %s", code, out)
		}
		d := oneJSON(t, out)
		return d["stage"].(string), d["next"].(string)
	}
	empty := t.TempDir()
	if s, next := stage(empty); s != stageNoSpec || !strings.Contains(next, "spec read") {
		t.Errorf("empty folder: %s, %s", s, next)
	}
	specOnly := t.TempDir()
	b, _ := os.ReadFile(filepath.Join(example, "spec.md"))
	os.WriteFile(filepath.Join(specOnly, "spec.md"), b, 0o644)
	if s, next := stage(specOnly); s != stageNoPlan || !strings.HasPrefix(next, "proofstack emit") {
		t.Errorf("spec only: %s, %s", s, next)
	}
	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, "spec.md"), []byte("# Spec\n\n## Requirements\n\n- **REQ-1** The API should be fast.\n"), 0o644)
	if s, _ := stage(bad); s != stageSpecIssues {
		t.Errorf("spec with issues: %s", s)
	}
	dir := copyExample(t)
	if s, next := stage(dir); s != stageNotApproved || !strings.HasPrefix(next, "proofstack plan") {
		t.Errorf("draft plan: %s, %s", s, next)
	}
	approve(t, dir)
	if s, next := stage(dir); s != stageNotRun || next != "proofstack run "+dir {
		t.Errorf("approved: %s, %s", s, next)
	}
	writeRun(t, dir, "")
	if s, _ := stage(dir); s != stagePassing {
		t.Errorf("passing run: %s", s)
	}
	writeRun(t, dir, "", "SC-2.1")
	if s, next := stage(dir); s != stageFailing || next != "proofstack show SC-2.1 "+dir {
		t.Errorf("failing run: %s, %s", s, next)
	}
	writeRun(t, dir, "sha256:old")
	if s, _ := stage(dir); s != stageStale {
		t.Errorf("old run: %s", s)
	}
}

// R5: show prints a requirement, scenario or step with its latest result.
func TestShow(t *testing.T) {
	dir := copyExample(t)
	approve(t, dir)
	writeRun(t, dir, "", "SC-1.2")
	get := func(id string) map[string]any {
		code, out, _ := call("--json", "show", id, dir)
		if code != 0 {
			t.Fatalf("show %s exited %d: %s", id, code, out)
		}
		return oneJSON(t, out)
	}
	req := get("REQ-1")
	if req["kind"] != "requirement" || req["covered_by"] == nil {
		t.Errorf("REQ-1: %v", req)
	}
	if cov := req["covered_by"].([]any)[0].(map[string]any); cov["id"] != "SC-1" || cov["status"] != "failed" {
		t.Errorf("REQ-1 covered by %v", cov)
	}
	sc := get("sc-1") // ids match in any case
	if sc["kind"] != "scenario" || sc["scenario"] == nil || sc["spec_scenario"] == nil || sc["result"] == nil {
		t.Errorf("SC-1: %v", sc)
	}
	st := get("SC-1.2")
	res, _ := st["result"].(map[string]any)
	if st["kind"] != "step" || res == nil || res["status"] != "failed" {
		t.Errorf("SC-1.2: %v", st)
	}
	_, human, _ := call("show", "SC-1.2", dir)
	if !strings.Contains(human, "expected 200, got 500") {
		t.Errorf("human show lacks expected and actual:\n%s", human)
	}
}

// R6: the same command run twice gives the same bytes.
func TestSameOutputTwice(t *testing.T) {
	dir := copyExample(t)
	approve(t, dir)
	writeRun(t, dir, "", "SC-3.1")
	tmp := t.TempDir()
	_, planOut, _ := call("read", dir)
	planJSON := filepath.Join(tmp, "plan.json")
	os.WriteFile(planJSON, []byte(planOut), 0o644)
	for _, args := range [][]string{
		{"status", dir}, {"--json", "status", dir},
		{"show", "REQ-2", dir}, {"--json", "show", "SC-3", dir},
		{"read", dir}, {"--json", "json", dir},
		{"--json", "spec", "read", filepath.Join(dir, "spec.md")},
		{"--json", "emit", "-o", filepath.Join(tmp, "e"), planJSON},
	} {
		_, a, _ := call(args...)
		_, b, _ := call(args...)
		if a != b {
			t.Errorf("%v gave different output", args)
		}
	}
	for _, f := range []string{"a.html", "b.html"} {
		if code, _, _ := call("plan", "-o", filepath.Join(tmp, f), dir); code != 0 {
			t.Fatal("plan failed")
		}
	}
	a, _ := os.ReadFile(filepath.Join(tmp, "a.html"))
	b, _ := os.ReadFile(filepath.Join(tmp, "b.html"))
	if !bytes.Equal(a, b) {
		t.Error("plan page differs between two runs")
	}
}

// R4: run --json gives the summary and only the failing steps, with expected
// and actual values. Exit 1 when a test fails.
func TestRunJSON(t *testing.T) {
	if _, err := exec.LookPath("hurl"); err != nil {
		t.Skip("hurl is not installed")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"state":"COMPLETED"}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	hurlFile := fmt.Sprintf(`# @scenario SC-1
# Check the job
# @step SC-1.1
# Job is done
GET %[1]s/job
HTTP 200
[Asserts]
jsonpath "$.state" == "COMPLETED"

# @step SC-1.2
# Job says DONE
GET %[1]s/job
HTTP 200
[Asserts]
jsonpath "$.state" == "DONE"
`, srv.URL)
	os.WriteFile(filepath.Join(dir, "01-job.hurl"), []byte(hurlFile), 0o644)
	os.WriteFile(filepath.Join(dir, hurl.MetaFile), []byte(`{"title":"Job","status":"Approved"}`), 0o644)

	page := filepath.Join(t.TempDir(), "evidence.html")
	code, out, _ := call("--json", "run", "--html", page, dir)
	if code != 1 {
		t.Fatalf("run exited %d, want 1:\n%s", code, out)
	}
	d := oneJSON(t, out)
	failing := d["failing"].([]any)
	if len(failing) != 1 {
		t.Fatalf("want one failing step, got %v", failing)
	}
	f := failing[0].(map[string]any)
	e := f["expects"].([]any)[0].(map[string]any)
	if f["id"] != "SC-1.2" || e["expected"] != "DONE" || e["actual"] != "COMPLETED" {
		t.Errorf("failing step: %v", f)
	}
	if _, err := os.Stat(runFile(dir)); err != nil {
		t.Errorf("run did not save %s", runFile(dir))
	}
	if b, err := os.ReadFile(page); err != nil || !strings.Contains(string(b), `href="#SC-1.2"`) {
		t.Errorf("run --html did not write an evidence page listing the failure (%v)", err)
	}
	code, out, _ = call("--json", "status", dir)
	if s := oneJSON(t, out)["stage"]; code != 0 || s != stageFailing {
		t.Errorf("status after run: %v", s)
	}
}

// addUncovered adds a requirement no scenario covers to the folder's spec.
func addUncovered(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, "spec.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	const req = "- **REQ-4** When a campaign is paused, the API shall pause it at the partner.\n"
	b = []byte(strings.Replace(string(b), "\n## Scenarios", req+"\n## Scenarios", 1))
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// HONEY-113: coverage lists every requirement, what covers it and its result.
func TestCoverage(t *testing.T) {
	dir := copyExample(t)
	writeRun(t, dir, "", "SC-2.1")
	code, out, _ := call("--json", "coverage", "--run", runFile(dir), dir)
	if code != 0 {
		t.Fatalf("full coverage exited %d: %s", code, out)
	}
	doc := oneJSON(t, out)
	if c := doc["coverage"].(map[string]any); c["complete"] != true {
		t.Errorf("complete = %v", c["complete"])
	}
	reqs := doc["coverage"].(map[string]any)["requirements"].([]any)
	results := map[string]string{}
	for _, r := range reqs {
		q := r.(map[string]any)
		results[q["id"].(string)] = q["result"].(string)
	}
	if want := map[string]string{"REQ-1": "passed", "REQ-2": "failed", "REQ-3": "passed"}; fmt.Sprint(results) != fmt.Sprint(want) {
		t.Errorf("results = %v, want %v", results, want)
	}

	// R3: an uncovered requirement comes first and the exit code is 1.
	addUncovered(t, dir)
	code, out, _ = call("--json", "coverage", dir)
	if code != 1 {
		t.Fatalf("coverage with a gap exited %d, want 1", code)
	}
	doc = oneJSON(t, out)
	first := doc["coverage"].(map[string]any)["requirements"].([]any)[0].(map[string]any)
	if first["id"] != "REQ-4" || first["covered"] != false {
		t.Errorf("first requirement = %v", first)
	}
	if gaps := fmt.Sprint(doc["coverage"].(map[string]any)["gaps"]); !strings.Contains(gaps, "REQ-4 is not covered by any scenario") {
		t.Errorf("gaps = %s", gaps)
	}
	if _, text, _ := call("coverage", dir); !strings.HasPrefix(text, "3 of 4 requirements covered\n\nGaps:\n  REQ-4 is not covered") {
		t.Errorf("text output:\n%s", text)
	}

	// R5: both pages show the gap at the top.
	tmp := t.TempDir()
	if code, out, _ := call("plan", "-o", filepath.Join(tmp, "plan.html"), dir); code != 0 {
		t.Fatalf("plan exited %d: %s", code, out)
	}
	if code, out, _ := call("evidence", "-o", filepath.Join(tmp, "evidence.html"), "--plan", dir, runFile(dir)); code != 0 {
		t.Fatalf("evidence exited %d: %s", code, out)
	}
	for _, page := range []string{"plan.html", "evidence.html"} {
		b, _ := os.ReadFile(filepath.Join(tmp, page))
		if !strings.Contains(string(b), "REQ-4 is not covered by any scenario") {
			t.Errorf("%s does not show the coverage gap", page)
		}
	}
}

// findSpec takes the path proofstack.json names, as given or relative to the
// folder, before falling back to a spec inside the folder.
func TestFindSpec(t *testing.T) {
	dir := t.TempDir()
	named := filepath.Join(dir, "specs", "sync-v2.md")
	tests := filepath.Join(dir, "tests")
	os.MkdirAll(filepath.Dir(named), 0o755)
	os.MkdirAll(tests, 0o755)
	os.WriteFile(named, []byte("x"), 0o644)
	old := filepath.Join(tests, "spec.md")
	os.WriteFile(old, []byte("x"), 0o644)
	wd, _ := os.Getwd()
	rel, err := filepath.Rel(wd, named)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ named, want string }{
		{named, named},                 // absolute
		{rel, named},                   // relative to where proofstack runs, even with spec.md beside the tests
		{"../specs/sync-v2.md", named}, // relative to the folder
		{"gone/spec.md", old},          // named file missing: same name in the folder
		{"", old},
	} {
		if got, _ := filepath.Abs(findSpec(tests, c.named)); got != c.want {
			t.Errorf("findSpec(%q) = %s, want %s", c.named, got, c.want)
		}
	}
}

// A .feature file is read as Gherkin, and its syntax errors name the line
// and column.
func TestSpecReadGherkin(t *testing.T) {
	dir := copyExample(t)
	code, out, _ := call("--json", "spec", "read", filepath.Join(dir, "spec.feature"))
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	doc := oneJSON(t, out)
	if src, _ := doc["source"].(map[string]any); src["format"] != "gherkin" {
		t.Errorf("source %v, want gherkin", doc["source"])
	}
	if reqs, _ := doc["requirements"].([]any); len(reqs) != 3 {
		t.Errorf("%d requirements, want 3", len(reqs))
	}

	bad := filepath.Join(dir, "bad.feature")
	if err := os.WriteFile(bad, []byte("Feature: x\n  Scenario: a\n    Given b\n  junk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := call("spec", "read", bad)
	if code != 2 || !strings.Contains(errOut, "bad.feature:4:3") || !strings.Contains(errOut, "fix line 4, column 3") {
		t.Errorf("exit %d, stderr:\n%s", code, errOut)
	}

	// Ids that can't be Gherkin tags are bad input, not a bug.
	ir := filepath.Join(dir, "login.json")
	if err := os.WriteFile(ir, []byte(`{"schema":"proofstack.spec/v1","requirements":[{"id":"LOGIN","text":"x"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = call("spec", "write", "--to", "gherkin", ir)
	if code != 2 || !strings.Contains(errOut, `"LOGIN"`) {
		t.Errorf("bad id: exit %d, stderr:\n%s", code, errOut)
	}

	// Files in two formats need --from, rather than one being read as the other.
	code, _, errOut = call("spec", "read", filepath.Join(dir, "spec.md"), filepath.Join(dir, "spec.feature"))
	if code != 2 || !strings.Contains(errOut, "different spec formats") {
		t.Errorf("mixed formats: exit %d, stderr:\n%s", code, errOut)
	}

	// A folder with only spec.feature uses it.
	if err := os.Remove(filepath.Join(dir, "spec.md")); err != nil {
		t.Fatal(err)
	}
	if got := findSpec(dir, ""); got != filepath.Join(dir, "spec.feature") {
		t.Errorf("findSpec = %q, want spec.feature", got)
	}

	// A spec.feature that can't be read is an issue to fix, not a failed status.
	if err := os.Rename(bad, filepath.Join(dir, "spec.feature")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = call("--json", "status", dir)
	if code != 0 {
		t.Fatalf("status exit %d\n%s%s", code, out, errOut)
	}
	if st := oneJSON(t, out); st["stage"] != stageSpecIssues {
		t.Errorf("stage %v, want %s", st["stage"], stageSpecIssues)
	}
}

// HONEY-115: the curl back end and JUnit reports through the CLI.
func TestCurlAndJUnit(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"state":"COMPLETED"}`)
	}))
	defer srv.Close()
	tmp := t.TempDir()
	planJSON := filepath.Join(tmp, "plan.json")
	plan := fmt.Sprintf(`{"schema":"proofstack.plan/v1","title":"Job","vars":[{"name":"base_url","value":%q}],
"scenarios":[{"id":"SC-1","title":"Check the job","steps":[
 {"id":"SC-1.1","kind":"http","name":"Job is done","request":{"method":"GET","url":"{{base_url}}/job"},
  "expect":[{"subject":"json","path":"$.state","op":"equals","value":"COMPLETED"}]},
 {"id":"SC-1.2","kind":"http","name":"Job says DONE","request":{"method":"GET","url":"{{base_url}}/job"},
  "expect":[{"subject":"json","path":"$.state","op":"equals","value":"DONE"}]}]}]}`, srv.URL)
	if err := os.WriteFile(planJSON, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "curl")
	if code, out, _ := call("--json", "emit", "--to", "curl", "-o", dir, planJSON); code != 0 {
		t.Fatalf("emit exited %d:\n%s", code, out)
	}
	if st, err := os.Stat(filepath.Join(dir, "01-check-the-job.sh")); err != nil || st.Mode().Perm()&0o100 == 0 {
		t.Errorf("the script should be there and executable: %v", err)
	}
	for _, args := range [][]string{{"read", dir}, {"read", "--from", "curl", dir}} {
		code, out, _ := call(args...)
		if code != 0 || !strings.Contains(out, `"SC-1.2"`) {
			t.Errorf("%v: exit %d\n%s", args, code, out)
		}
	}
	page := filepath.Join(tmp, "evidence.html")
	code, out, _ := call("--json", "run", "--html", page, dir)
	if code != 1 {
		t.Fatalf("run exited %d, want 1:\n%s", code, out)
	}
	f := oneJSON(t, out)["failing"].([]any)[0].(map[string]any)
	e := f["expects"].([]any)[0].(map[string]any)
	if f["id"] != "SC-1.2" || e["expected"] != "DONE" || e["actual"] != "COMPLETED" {
		t.Errorf("failing step: %v", f)
	}
	if b, err := os.ReadFile(page); err != nil || !strings.Contains(string(b), `href="#SC-1.2"`) {
		t.Errorf("no evidence page for the curl run (%v)", err)
	}
	// The plan is not approved yet, so status points at the plan page,
	// which draws a curl folder too.
	if code, out, _ := call("--json", "status", dir); code != 0 || oneJSON(t, out)["stage"] != stageNotApproved {
		t.Errorf("status on a curl folder: %d %s", code, out)
	}
	planPage := filepath.Join(tmp, "plan.html")
	if code, out, _ := call("--json", "plan", "-o", planPage, dir); code != 0 {
		t.Errorf("plan on a curl folder: exit %d\n%s", code, out)
	} else if b, _ := os.ReadFile(planPage); !strings.Contains(string(b), "01-check-the-job.sh") {
		t.Errorf("the plan page should name the curl script")
	}
	if code, out, _ := call("--json", "json", dir); code != 0 || !strings.Contains(out, `"Job says DONE"`) {
		t.Errorf("json on a curl folder: exit %d\n%s", code, out)
	}
	if code, out, _ := call("--json", "serve", dir); code != 2 || !strings.Contains(out, "curl tests") {
		t.Errorf("serve on a curl folder: exit %d, want 2\n%s", code, out)
	}

	xml := filepath.Join(tmp, "results.xml")
	os.WriteFile(xml, []byte(`<testsuite name="unit"><testcase name="ok" time="0.1"/><testcase name="bad"><failure message="boom">sent Bearer abcdef123456</failure></testcase></testsuite>`), 0o644)
	code, out, _ = call("--json", "run", "--html", filepath.Join(tmp, "junit.html"), xml)
	if code != 1 || oneJSON(t, out)["status"] != "failed" {
		t.Errorf("run on a JUnit report: exit %d\n%s", code, out)
	}
	if b, err := os.ReadFile(filepath.Join(tmp, ".proofstack", "run.json")); err != nil {
		t.Errorf("the JUnit run was not saved beside the report: %v", err)
	} else if strings.Contains(string(b), "abcdef123456") {
		t.Errorf("the token in the JUnit failure was not masked")
	}

	gapPlan := filepath.Join(tmp, "gap.json")
	os.WriteFile(gapPlan, []byte(`{"schema":"proofstack.plan/v1","title":"G","scenarios":[{"id":"SC-1","title":"t","steps":[
 {"id":"SC-1.1","kind":"ui","name":"click","ui":{"action":"click"}}]}]}`), 0o644)
	os.WriteFile(filepath.Join(tmp, "notjunit.xml"), []byte(`<html/>`), 0o644)
	for _, args := range [][]string{
		{"emit", "--to", "curl", "-o", filepath.Join(tmp, "g"), gapPlan},
		{"emit", "--to", "playwright", "-o", filepath.Join(tmp, "p"), planJSON},
		{"read", "--from", "curl", example},
		{"read", "--from", "rst", dir},
		{"read", tmp},
		{"run", filepath.Join(tmp, "notjunit.xml")},
	} {
		if code, out, _ := call(append([]string{"--json"}, args...)...); code != 2 {
			t.Errorf("%v: exit %d, want 2\n%s", args, code, out)
		}
	}
}

// HONEY-117: plugins on PATH show in formats, a built-in wins over a
// plugin of the same name, and a broken plugin is reported, not fatal.
func TestFormatsAndPlugins(t *testing.T) {
	dir := t.TempDir()
	caps := "#!/bin/sh\necho '{\"protocol\":1,\"caps\":{\"kinds\":[\"http\"]}}'\n"
	for name, script := range map[string]string{
		"proofstack-hurl":   caps,
		"proofstack-extra":  caps,
		"proofstack-broken": "#!/bin/sh\necho '{not json'\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	code, out, errOut := call("--json", "formats")
	if code != 0 {
		t.Fatalf("formats exited %d: %s", code, errOut)
	}
	var doc struct {
		Spec []string     `json:"spec"`
		Test []formatInfo `json:"test"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]formatInfo{}
	for _, f := range doc.Test {
		got[f.Source+" "+f.Name] = f
	}
	if f := got["plugin hurl"]; !f.Shadowed {
		t.Errorf("the hurl plugin is not marked as shadowed: %+v", f)
	}
	if f := got["plugin extra"]; f.Caps == nil || len(f.Caps.Kinds) != 1 {
		t.Errorf("the extra plugin's caps are missing: %+v", f)
	}
	if f := got["plugin broken"]; !strings.Contains(f.Error, "invalid JSON") {
		t.Errorf("the broken plugin's error is missing: %+v", f)
	}
	for _, name := range []string{"built-in hurl", "built-in curl"} {
		if got[name].Caps == nil {
			t.Errorf("%s is missing", name)
		}
	}
	if len(doc.Spec) == 0 {
		t.Error("no spec formats listed")
	}

	if b, err := testFormat("hurl"); err != nil || b != backends["hurl"] {
		t.Errorf("testFormat(hurl) gave %v, %v; want the built-in", b, err)
	}
	if b, err := testFormat("extra"); err != nil || b.Name() != "extra" {
		t.Errorf("testFormat(extra) gave %v, %v; want the plugin", b, err)
	}
	if code, _, errOut := call("conformance", "--format", "broken"); code != 2 || !strings.Contains(errOut, "proofstack-broken caps") {
		t.Errorf("conformance with a broken plugin exited %d: %s", code, errOut)
	}
	if code, _, errOut := call("conformance", "--format", "nosuch"); code != 2 || !strings.Contains(errOut, "proofstack-nosuch") {
		t.Errorf("an unknown format exited %d: %s", code, errOut)
	}
}

// HONEY-117: a folder written by a plugin works with read, run, status,
// plan and json like a built-in folder, and secrets are masked in its report.
func TestPluginFolder(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("the example plugin needs python3")
	}
	pluginDir, err := filepath.Abs("../../examples/plugins/pyhttp")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", pluginDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const secret = "s3cret-value-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Echo the token back, so masking has something to hide.
		fmt.Fprintf(w, `{"zeta":1,"alpha":%q,"state":"COMPLETED"}`, r.Header.Get("X-Key"))
	}))
	defer srv.Close()
	tmp := t.TempDir()
	planJSON := filepath.Join(tmp, "plan.json")
	// The body's keys are not sorted, which once made parse read a fresh
	// file as edited by hand.
	plan := fmt.Sprintf(`{"schema":"proofstack.plan/v1","title":"Job","vars":[{"name":"base_url","value":%q},{"name":"key","secret":true}],
"scenarios":[{"id":"SC-1","title":"Check the job","steps":[
 {"id":"SC-1.1","kind":"http","name":"Job is done","request":{"method":"POST","url":"{{base_url}}/job","headers":[{"name":"X-Key","value":"{{key}}"}],"body":{"json":{"zeta":1,"alpha":"b"}}},
  "expect":[{"subject":"json","path":"$.state","op":"equals","value":"COMPLETED"},{"subject":"json","path":"$.alpha","op":"equals","value":"nope"}]}]}]}`, srv.URL)
	if err := os.WriteFile(planJSON, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "py")
	if code, out, errOut := call("--json", "emit", "--to", "pyhttp", "-o", dir, planJSON); code != 0 {
		t.Fatalf("emit exited %d:\n%s%s", code, out, errOut)
	}
	if code, out, errOut := call("read", dir); code != 0 || !strings.Contains(out, `"SC-1.1"`) {
		t.Fatalf("read without --from: exit %d\n%s%s", code, out, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "vars.env"), []byte("key="+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := call("--json", "run", dir)
	if code != 1 {
		t.Fatalf("run exited %d, want 1 (one check fails):\n%s%s", code, out, errOut)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".proofstack", "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), secret) || strings.Contains(out, secret) {
		t.Errorf("the secret was not masked in the plugin's report")
	}
	if !strings.Contains(string(b), `"format":"pyhttp"`) && !strings.Contains(string(b), `"format": "pyhttp"`) {
		t.Errorf("the saved report is not the plugin's:\n%s", b)
	}
	for _, args := range [][]string{{"--json", "status", dir}, {"--json", "plan", "-o", filepath.Join(tmp, "plan.html"), dir}, {"--json", "json", dir}} {
		if code, out, errOut := call(args...); code != 0 {
			t.Errorf("%v: exit %d\n%s%s", args, code, out, errOut)
		}
	}
}

// HONEY-118: the plan page draws a scenario Hurl can't hold straight from
// the Plan IR, with browser steps in words, between scenarios drawn as Hurl.
func TestPlanPageBrowserSteps(t *testing.T) {
	tmp := t.TempDir()
	ir := `{"schema":"proofstack.plan/v1","title":"Shop","vars":[{"name":"base_url","value":"http://localhost:9/"}],"scenarios":[
 {"id":"SC-1","title":"Save in the browser","source":{"file":"001-save.spec.ts"},"steps":[
  {"id":"SC-1.1","kind":"ui","name":"Open the form","ui":{"action":"goto","url":"{{base_url}}/form"},
   "expect":[{"subject":"element","path":"li.item","op":"count","value":1},{"subject":"element","path":".error","op":"exists","not":true}]},
  {"id":"SC-1.2","kind":"ui","name":"Type a name","ui":{"action":"fill","target":{"role":"textbox","name":"Name"},"value":"Ada"}},
  {"id":"SC-1.3","kind":"native","name":"Wait","native":{"format":"uifake","code":"await page.waitForTimeout(1)"}}]},
 {"id":"SC-2","title":"Read the API","steps":[
  {"id":"SC-2.1","kind":"http","name":"Get it","request":{"method":"GET","url":"{{base_url}}/x"},
   "expect":[{"subject":"status","op":"equals","value":200}]}]}]}`
	irFile := filepath.Join(tmp, "ir.json")
	script := "#!/bin/sh\ncase \"$1\" in\ncaps) echo '{\"protocol\":1,\"caps\":{\"kinds\":[\"http\",\"ui\",\"native\"]}}';;\nparse) cat '" + irFile + "';;\nesac\n"
	bin := filepath.Join(tmp, "bin")
	dir := filepath.Join(tmp, "tests")
	for _, d := range []string{bin, dir} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string]string{
		irFile:                                   ir,
		filepath.Join(bin, "proofstack-uifake"):  script,
		filepath.Join(dir, ".proofstack-format"): "uifake\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	code, out, errOut := call("--json", "json", dir)
	if code != 0 {
		t.Fatalf("json exited %d:\n%s%s", code, out, errOut)
	}
	var p hurl.Plan
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Scenarios) != 2 || p.Steps != 4 || p.Title != "Shop" || p.Target != "localhost:9/" {
		t.Fatalf("got %d scenarios, %d steps, title %q, target %q", len(p.Scenarios), p.Steps, p.Title, p.Target)
	}
	ui, api := p.Scenarios[0], p.Scenarios[1]
	if ui.N != 1 || api.N != 2 || ui.File != "001-save.spec.ts" {
		t.Errorf("scenarios out of order or misnamed: %d %q, %d", ui.N, ui.File, api.N)
	}
	if got := ui.Steps[1].Action; got != `Type "Ada" into the Name field` {
		t.Errorf("fill step reads %q", got)
	}
	checks := ui.Steps[0].Asserts
	if len(checks) != 2 || checks[0].Op != "appears" || checks[0].Value != "once" || checks[1].Op != "is not on the page" {
		t.Errorf("element checks read %+v", checks)
	}
	if st := ui.Steps[2]; st.Body != "await page.waitForTimeout(1)" || st.BodyKind != "uifake" {
		t.Errorf("native step: %+v", st)
	}
	if !strings.Contains(ui.Steps[0].Source, `"action": "goto"`) {
		t.Errorf("the step's copy text is not its Plan IR:\n%s", ui.Steps[0].Source)
	}
	if st := api.Steps[0]; st.Method != "GET" || st.Action != "" {
		t.Errorf("the API step was not drawn as a request: %+v", st)
	}
	if code, out, errOut := call("--json", "plan", "-o", filepath.Join(tmp, "plan.html"), dir); code != 0 {
		t.Errorf("plan: exit %d\n%s%s", code, out, errOut)
	}
}

func TestLoadAsHurlKeepsPlanOrder(t *testing.T) {
	ir := &plan.Plan{Title: "Many"}
	for i := 1; i <= 101; i++ {
		ir.Scenarios = append(ir.Scenarios, plan.Scenario{
			ID: fmt.Sprintf("SC-%d", i), Title: fmt.Sprintf("Scenario %d", i),
			Steps: []plan.Step{{ID: fmt.Sprintf("SC-%d.1", i), Kind: "http", Name: "Get", Request: &plan.Request{Method: "GET", URL: "http://x/"}}},
		})
	}
	p, err := loadAsHurl(t.TempDir(), ir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenarios) != 101 {
		t.Fatalf("got %d scenarios", len(p.Scenarios))
	}
	for i, sc := range p.Scenarios {
		if want := fmt.Sprintf("Scenario %d", i+1); sc.Title != want || sc.N != i+1 {
			t.Fatalf("scenario %d is %q (N=%d), want %q", i, sc.Title, sc.N, want)
		}
	}
}

func TestPublish(t *testing.T) {
	dir := copyExample(t)
	tmp := t.TempDir()
	planHTML := filepath.Join(tmp, "plan.html")
	if code, _, errOut := call("plan", "-o", planHTML, dir); code != 0 {
		t.Fatalf("plan exited %d: %s", code, errOut)
	}
	site := filepath.Join(tmp, "site")
	code, out, errOut := call("--json", "publish", "--site", site, "--base-url", "https://pages.example/ps/", planHTML)
	if code != 0 {
		t.Fatalf("publish exited %d: %s %s", code, out, errOut)
	}
	doc := oneJSON(t, out)
	if doc["ticket"] != "DEMO-142" || doc["index"] != "https://pages.example/ps/DEMO-142/index.html" {
		t.Fatalf("got %v", doc)
	}
	pg := doc["pages"].([]any)[0].(map[string]any)
	if pg["latest_url"] != "https://pages.example/ps/DEMO-142/plan.html" || pg["new"] != true ||
		!strings.HasPrefix(pg["url"].(string), "https://pages.example/ps/DEMO-142/plan-") {
		t.Fatalf("got %v", pg)
	}
	if _, err := os.Stat(filepath.Join(site, "DEMO-142", "plan.html")); err != nil {
		t.Fatal(err)
	}
	code, out, _ = call("--json", "publish", "--site", site, planHTML)
	if code != 0 || oneJSON(t, out)["pages"].([]any)[0].(map[string]any)["new"] != false {
		t.Fatalf("publishing again: %d %s", code, out)
	}

	plain := filepath.Join(tmp, "plain.html")
	if err := os.WriteFile(plain, []byte("<html><head></head></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := call("--json", "publish", "--site", site, plain); code != 2 || !strings.Contains(out, "not a proofstack page") {
		t.Fatalf("a plain page: %d %s", code, out)
	}
	if code, _, _ := call("publish", "--site", site, "--ticket", "../x", planHTML); code != 2 {
		t.Fatalf("a bad ticket key exited %d", code)
	}
	if code, _, _ := call("publish", "--site", site, "--base-url", "pages.example", planHTML); code != 2 {
		t.Fatalf("a base URL with no scheme exited %d", code)
	}
}

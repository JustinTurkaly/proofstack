package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
)

// savedAndSource emits one plan twice: with its scripts, and with its
// source only.
func savedAndSource(t *testing.T, planJSON string) (saved, source string) {
	t.Helper()
	tmp := t.TempDir()
	file := filepath.Join(tmp, "in.json")
	if err := os.WriteFile(file, []byte(planJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	// The same folder name, since a page may show it.
	saved, source = filepath.Join(tmp, "a", "tests"), filepath.Join(tmp, "b", "tests")
	for dir, flags := range map[string][]string{saved: nil, source: {"--source-only"}} {
		args := append([]string{"--json", "emit", "--to", "curl", "-o", dir}, flags...)
		if code, out, _ := call(append(args, file)...); code != 0 {
			t.Fatalf("emit %v exited %d:\n%s", flags, code, out)
		}
	}
	return saved, source
}

func fileNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func TestSourceOnlyRunsAndShowsTheSameEvidence(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", "Thu, 01 Jan 2026 00:00:00 GMT")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"state":"COMPLETED"}`)
	}))
	defer srv.Close()
	saved, source := savedAndSource(t, fmt.Sprintf(`{"schema":"proofstack.plan/v1","title":"Job","vars":[{"name":"base_url","value":%q}],
"scenarios":[
 {"id":"SC-1","title":"Check the job","covers":["REQ-1"],"steps":[
  {"id":"SC-1.1","kind":"http","name":"Job is done","request":{"method":"GET","url":"{{base_url}}/job"},
   "capture":[{"name":"state","subject":"json","path":"$.state"}],
   "expect":[{"subject":"json","path":"$.state","op":"equals","value":"COMPLETED"}]},
  {"id":"SC-1.2","kind":"cli","name":"Say it","cli":{"command":"echo","args":["it's {{state}} <&>"]},
   "expect":[{"subject":"stdout","op":"equals","value":"it's DONE <&>\n"}]}]},
 {"id":"SC-2","title":"A script that breaks","steps":[
  {"id":"SC-2.1","kind":"native","name":"Stop early","native":{"format":"curl","code":"no_such_command\nexit 7"}}]},
 {"id":"SC-3","title":"A speed step between others","steps":[
  {"id":"SC-3.1","kind":"cli","name":"Before","cli":{"command":"true"}},
  {"id":"SC-3.2","kind":"speed","name":"Quick","speed":{"command":{"command":"true"},"samples":1,"rounds":1},
   "expect":[{"subject":"error_rate","op":"at_most","value":0}]}]}]}`, srv.URL))
	if got := fileNames(t, source); got != "proofstack.json proofstack.plan.json" {
		t.Fatalf("a source-only folder holds %s", got)
	}

	_, wantPlan, _ := call("read", saved)
	if code, got, _ := call("read", source); code != 0 || got != wantPlan {
		t.Errorf("read exited %d and gave another plan:\n%s\nwant\n%s", code, got, wantPlan)
	}
	// What two runs of the same tests never share: times and temporary names.
	moving := regexp.MustCompile(`"(started_at|duration_ms|p50|p95|p99|mean|max|per_second)": *("[^"]*"|[\d.]+)`)
	results := func(dir string) string {
		if code, out, errOut := call("--json", "run", dir); code != 2 {
			t.Fatalf("run %s exited %d, want 2 for the script that breaks:\n%s%s", dir, code, out, errOut)
		}
		ir, err := os.ReadFile(runFile(dir))
		if err != nil {
			t.Fatal(err)
		}
		return moving.ReplaceAllString(strings.ReplaceAll(string(ir), dir, "DIR"), "T")
	}
	// One run shown with each folder's plan, so no time can differ.
	page := func(dir string) string {
		file := filepath.Join(t.TempDir(), "evidence.html")
		if code, out, _ := call("--json", "evidence", "--plan", dir, "-o", file, runFile(saved)); code != 0 {
			t.Fatalf("evidence exited %d:\n%s", code, out)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	wantIR, gotIR := results(saved), results(source)
	if gotIR != wantIR {
		t.Errorf("the runs differ:\n%s\nwant\n%s", gotIR, wantIR)
	}
	if page(source) != page(saved) {
		t.Error("the evidence pages differ")
	}
	if strings.Contains(gotIR, "proofstack-curl-") {
		t.Error("the run names the temporary folder the scripts were made in")
	}
	if m, _ := filepath.Glob(filepath.Join(source, "*.sh")); len(m) > 0 {
		t.Errorf("the run left scripts in the folder: %v", m)
	}
	if code, out, _ := call("--json", "status", source); code != 0 || strings.Contains(out, "run_out_of_date") {
		t.Errorf("status exited %d:\n%s", code, out)
	}
	code, findings := lintFindings(t, source)
	if code != 0 || len(findings) != 2 {
		t.Fatalf("lint exited %d with %v", code, findings)
	}
	b, _ := os.ReadFile(filepath.Join(source, curl.SourceFile))
	for _, f := range findings {
		if f.File != curl.SourceFile || !strings.Contains(strings.Split(string(b), "\n")[f.Line-1], f.ID) {
			t.Errorf("lint points %s at %s:%d", f.ID, f.File, f.Line)
		}
	}
}

func TestSwitchToSourceOnly(t *testing.T) {
	const onePlan = `{"schema":"proofstack.plan/v1","title":"T","scenarios":[{"id":"SC-1","title":"%s","steps":[{"id":"SC-1.1","kind":"cli","name":"Run","cli":{"command":"echo","args":["a > b"]},"expect":[{"subject":"stdout","op":"equals","value":"a > b\n"}]}]}]}`
	dir, _ := savedAndSource(t, fmt.Sprintf(onePlan, "One"))
	put := func(path, body string) string {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	get := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	in := func(body string) string { return put(filepath.Join(t.TempDir(), "in.json"), body) }
	source := []string{"--json", "emit", "--to", "curl", "--source-only"}

	// Things emit didn't write: a helper, a vars file and hand edits to
	// proofstack.json.
	put(filepath.Join(dir, "helper.sh"), "#!/bin/sh\necho mine\n")
	put(filepath.Join(dir, "vars.env"), "api_token=hunter2\n")
	const meta = `{"title":"T","status":"Approved","scenario_requires":{"SC-1":{"dataset":"two"}}}`
	put(filepath.Join(dir, plan.MetaFile), meta)
	before := fileNames(t, dir)
	_, ir, _ := call("read", dir)

	refused := func(why string, args ...string) {
		t.Helper()
		if code, out, _ := call(append(source, args...)...); code != 2 || fileNames(t, dir) != before {
			t.Fatalf("%s: exit %d, folder %s\n%s", why, code, fileNames(t, dir), out)
		}
	}
	refused("a plan beside saved scripts", "-o", dir, in(fmt.Sprintf(onePlan, "Another")))
	for _, name := range []string{"01-one.sh", curl.Runtime} {
		was := get(name)
		put(filepath.Join(dir, name), was+"# mine\n")
		refused("an edited "+name, dir)
		put(filepath.Join(dir, name), was)
	}

	code, out, _ := call(append(source, dir)...)
	if code != 0 || fileNames(t, dir) != "helper.sh proofstack.json proofstack.plan.json vars.env" {
		t.Fatalf("switching: exit %d, folder %s\n%s", code, fileNames(t, dir), out)
	}
	if removed := oneJSON(t, out)["removed"].([]any); len(removed) != 2 {
		t.Errorf("removed %v, want the script and the runtime", removed)
	}
	if get(plan.MetaFile) != meta {
		t.Errorf("switching changed proofstack.json:\n%s", get(plan.MetaFile))
	}
	if _, again, _ := call("read", dir); again != ir {
		t.Error("the plan changed when its scripts went")
	}

	// What read prints emits the same script, < and > included.
	saved, _ := savedAndSource(t, fmt.Sprintf(onePlan, "One"))
	_, savedIR, _ := call("read", saved)
	back := t.TempDir()
	call("emit", "--to", "curl", "-o", back, in(savedIR))
	a, _ := os.ReadFile(filepath.Join(saved, "01-one.sh"))
	if b, _ := os.ReadFile(filepath.Join(back, "01-one.sh")); len(a) == 0 || string(a) != string(b) {
		t.Errorf("read and emit changed the script:\n%s", b)
	}

	if code, out, _ := call("--json", "emit", "--to", "curl", "-o", dir, in(ir)); code != 2 || !strings.Contains(out, "--source-only") {
		t.Errorf("scripts came back without being asked for: exit %d\n%s", code, out)
	}
	if code, _, _ := call("--json", "emit", "--source-only", "-o", t.TempDir(), in(ir)); code != 2 {
		t.Errorf("--source-only with Hurl exited %d, want 2", code)
	}
	code, out, _ = call(append(source, "-o", dir, in(fmt.Sprintf(onePlan, "New")))...)
	if code != 0 || oneJSON(t, out)["status_cleared"] == nil {
		t.Errorf("changed tests kept their approval: exit %d\n%s", code, out)
	}
}

func TestPartFolderOfSourceOnly(t *testing.T) {
	var scenarios []map[string]any
	for _, id := range []string{"SC-1", "SC-2", "SC-3"} {
		scenarios = append(scenarios, map[string]any{"id": id, "title": "Scenario " + id, "steps": []any{
			map[string]any{"id": id + ".1", "kind": "cli", "name": "Run", "cli": map[string]any{"command": "true"}}}})
	}
	b, _ := json.Marshal(map[string]any{"schema": plan.Schema, "title": "T", "scenarios": scenarios})
	_, dir := savedAndSource(t, string(b))
	whole, err := readTestPlan(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	part, err := partFolder(dir, whole, []string{"SC-1", "SC-3"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(part)
	p, err := readTestPlan(part, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenarios) != 2 || p.Scenarios[0].ID != "SC-1" || p.Scenarios[1].Source.File != whole.Scenarios[2].Source.File {
		t.Errorf("the part holds %+v", p.Scenarios)
	}
}

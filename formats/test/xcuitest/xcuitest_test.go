package xcuitest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

const example = "../../../examples/app-steps/"

func result(t *testing.T, dir string) (*run.Report, map[string]run.Step) {
	t.Helper()
	r, err := Backend{}.Run(context.Background(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]run.Step{}
	for _, sc := range r.Scenarios {
		for _, s := range sc.Steps {
			steps[s.ID] = s
		}
	}
	return r, steps
}

func TestSavedResults(t *testing.T) {
	r, s := result(t, example+"fixtures/passed")
	if r.Status != run.Passed || r.Summary.Passed != 5 || len(r.Commit) != 40 || r.DurationMs != 9300 || r.StartedAt.Year() != 2026 {
		t.Errorf("%+v", r)
	}
	if e := s["T-1.2"].Expects; len(e) != 2 || string(e[1].Actual) != `"Tally: 3"` {
		t.Errorf("%+v", e)
	}
	if a := s["T-1.2"].Attachments; len(a) != 1 || !strings.HasPrefix(a[0].Path, "results/attachments/") {
		t.Errorf("%+v", a)
	}
	if len(r.Recordings) != 1 || r.Recordings[0].Scenario != "T-1" || r.Recordings[0].Bytes == 0 {
		t.Errorf("%+v", r.Recordings)
	}

	r, s = result(t, example+"fixtures/failed")
	if r.Status != run.Failed || s["T-1.1"].Status != run.Passed {
		t.Errorf("%+v", r)
	}
	// Xcode was happy with this step; the plan isn't.
	if st := s["T-1.2"]; st.Status != run.Failed || string(st.Expects[0].Actual) != `"2"` || !strings.Contains(st.Expects[1].Message, "never saw") {
		t.Errorf("%+v", st)
	}
	st := s["T-1.3"]
	if st.Status != run.Failed || len(st.Expects) != 2 || st.Expects[1].Name != "Count after reset" || string(st.Expects[1].Expected) != `"0"` || string(st.Expects[1].Actual) != `"2"` {
		t.Errorf("%+v", st)
	}
	if len(st.Attachments) != 1 || st.Attachments[0].Name != "Screen when it failed" {
		t.Errorf("%+v", st.Attachments)
	}
	if st := s["T-2.1"]; st.Status != run.Errored || !strings.Contains(st.Error, "was not run") || s["T-2.2"].Status != run.Skipped {
		t.Errorf("%+v %+v", st, s["T-2.2"])
	}
}

// saved writes a folder with one test of two steps and the results given.
// Each record is kept in the try its key names.
func saved(t *testing.T, tests string, records map[int][]string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, s string) {
		p := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(s), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	write(PlanFile, `{"schema":"proofstack.plan/v1","title":"T","scenarios":[{"id":"S","title":"s","steps":[
	 {"id":"S.1","kind":"app","name":"one","app":{"test":"A/testA"}},
	 {"id":"S.2","kind":"app","name":"two","app":{"test":"A/testA"},"expect":[{"subject":"shown","name":"N","op":"at_least","value":3}]}]}]}`)
	write("results/tests.json", `{"testNodes":[{"nodeType":"Test Plan","children":[{"nodeType":"Test Suite","children":[`+tests+`]}]}]}`)
	var files []map[string]any
	n := 0
	for try, rs := range records {
		for _, r := range rs {
			n++
			name := fmt.Sprintf("%d.json", n)
			write("results/attachments/"+name, `{"proofstack":"app-step/v1",`+r+`}`)
			files = append(files, map[string]any{"exportedFileName": name, "suggestedHumanReadableName": "proofstack-record_0_X.json", "repetitionNumber": try})
		}
	}
	files = append(files, map[string]any{"exportedFileName": "../tests.json", "suggestedHumanReadableName": "proofstack-record", "repetitionNumber": 9})
	files[len(files)-1]["repetitionNumber"] = len(records)
	b, _ := json.Marshal([]map[string]any{{"testIdentifier": "A/testA()", "attachments": files}})
	write("results/attachments/manifest.json", string(b))
	return dir
}

func step(n int, id string, more ...string) []string {
	out := []string{fmt.Sprintf(`"n":%d,"type":"start","step":%q`, n, id)}
	for i, m := range more {
		out = append(out, fmt.Sprintf(`"n":%d,"step":%q,%s`, n+i+1, id, m))
	}
	return out
}

func TestTestsThatDontGoToPlan(t *testing.T) {
	end := `"type":"end","failures":0`
	both := append(step(1, "S.1", end), step(5, "S.2", `"type":"saw","check":"N","value":3`, end)...)
	kase := func(result, children string) string {
		return `{"nodeType":"Test Case","nodeIdentifier":"A/testA()","result":"` + result + `","durationInSeconds":1,"children":[` + children + `]}`
	}
	fail := func(m string) string { return `{"nodeType":"Failure Message","name":"` + m + `"}` }

	_, s := result(t, saved(t, kase("Passed", ""), map[int][]string{1: both}))
	if s["S.1"].Status != run.Passed || s["S.2"].Status != run.Passed {
		t.Errorf("a good run: %+v", s)
	}
	// Only the last try counts, and the page says there were two.
	first := append(step(1, "S.1", end), step(5, "S.2", `"type":"saw","check":"N","value":1`)...)
	tries := `{"nodeType":"Repetition","children":[` + fail("A.swift:3: first") + `]},{"nodeType":"Repetition","children":[]}`
	_, s = result(t, saved(t, kase("Passed", tries), map[int][]string{1: first, 2: both}))
	if s["S.2"].Status != run.Passed || s["S.2"].Tries != 2 {
		t.Errorf("a retried test: %+v", s["S.2"])
	}
	_, s = result(t, saved(t, kase("Skipped", ""), nil))
	if s["S.1"].Status != run.Skipped || s["S.2"].Status != run.Skipped || !strings.Contains(s["S.1"].Error, "was skipped") {
		t.Errorf("a skipped test: %+v", s)
	}
	_, s = result(t, saved(t, kase("Failed", fail("setUp blew up")), nil))
	if s["S.1"].Status != run.Errored || !strings.Contains(s["S.1"].Error, "setUp blew up") {
		t.Errorf("a test that failed first: %+v", s["S.1"])
	}
	_, s = result(t, saved(t, kase("Failed", fail("tearDown blew up")), map[int][]string{1: both}))
	if s["S.1"].Status != run.Passed || s["S.2"].Status != run.Failed || !strings.Contains(s["S.2"].Error, "outside its steps: tearDown blew up") {
		t.Errorf("a test that failed last: %+v", s["S.2"])
	}
	typo := append(step(1, "S.1", end), step(5, "S.3", end)...)
	_, s = result(t, saved(t, kase("Passed", ""), map[int][]string{1: typo}))
	if s["S.2"].Status != run.Errored || !strings.Contains(s["S.2"].Error, "but took S.3") {
		t.Errorf("a step by another id: %+v", s["S.2"])
	}
	// Failures go to the step they happened in, and one between steps is
	// still told.
	some := append(step(1, "S.1", `"type":"end","failures":1`), `"n":5,"type":"start","step":"S.2","failures":2`)
	some = append(some, step(5, "S.2", `"type":"saw","check":"N","value":3`, `"type":"end","failures":1`)[1:]...)
	_, s = result(t, saved(t, kase("Failed", fail("a")+","+fail("between")+","+fail("c")), map[int][]string{1: some}))
	if s["S.1"].Error != "a" || s["S.2"].Error != "c\nA/testA failed outside its steps: between" || s["S.2"].Expects[0].Status != run.Passed {
		t.Errorf("failures by step: %+v %+v", s["S.1"], s["S.2"])
	}
	// What was seen after a step ended is not that step's.
	late := append(step(1, "S.1", end), step(5, "S.2", end, `"type":"saw","check":"N","value":3`)...)
	if _, s = result(t, saved(t, kase("Passed", ""), map[int][]string{1: late})); s["S.2"].Status != run.Failed {
		t.Errorf("seen too late: %+v", s["S.2"])
	}
	// A step taken twice is judged on its last go, which stopped.
	twice := append(step(1, "S.1", end), step(3, "S.1")...)
	if _, s = result(t, saved(t, kase("Failed", fail("crash")), map[int][]string{1: twice})); s["S.1"].Status != run.Failed || s["S.1"].Error != "crash" {
		t.Errorf("a second go that crashed: %+v", s["S.1"])
	}
	// The last try counts even when it kept nothing.
	r, _ := result(t, saved(t, kase("Failed", tries), map[int][]string{1: both}))
	if r.Summary.Passed != 0 {
		t.Errorf("an empty last try: %+v", r.Summary)
	}
	// A skip part-way is not a pass; one before anything is a skip.
	skip := `"type":"skip","error":"no camera"`
	for name, tc := range map[string]struct {
		records []string
		status  string
	}{
		"between steps": {step(1, "S.1", end), run.Errored},
		"in a step":     {append(step(1, "S.1", end), step(5, "S.2", skip)...), run.Errored},
		"in the first":  {step(1, "S.1", skip), run.Skipped},
		"before a step": {nil, run.Skipped},
	} {
		if r, _ := result(t, saved(t, kase("Skipped", ""), map[int][]string{1: tc.records})); r.Status != tc.status {
			t.Errorf("skipped %s: %s", name, r.Status)
		}
	}
	if r, _ := result(t, saved(t, kase("Expected Failure", fail("known")), map[int][]string{1: both})); r.Status != run.Passed {
		t.Errorf("an expected failure: %+v", r)
	}
}

// Results that can't prove the commit asked for are refused.
func TestResultsForACommit(t *testing.T) {
	for export, want := range map[string]string{
		`{"commit":"abc1234567"}`:              "",
		`{"commit":"abc1234567","dirty":true}`: "files were changed",
		`{"commit":""}`:                        "don't say which commit",
		`{"commit":"ffff"}`:                    "from commit ffff",
	} {
		dir := saved(t, "", nil)
		if err := os.WriteFile(filepath.Join(dir, "results/export.json"), []byte(export), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Backend{}.Run(WithCommit(context.Background(), "abc1234"), dir, nil)
		if want == "" && err != nil || want != "" && (!errors.Is(err, ErrWrongResults) || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", export, err)
		}
	}
}

func TestTwoDevicesAreRefused(t *testing.T) {
	kase := `{"nodeType":"Test Case","nodeIdentifier":"A/testA()","result":"Passed","duration":"1m 4s"}`
	dir := saved(t, kase, map[int][]string{1: step(1, "S.1")})
	if res, err := readResults(filepath.Join(dir, Results)); err != nil || res.Tests["A/testA"].Ms != 64000 {
		t.Errorf("%+v %v", res, err)
	}
	p := filepath.Join(dir, "results/attachments/manifest.json")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), `"exportedFileName"`, `"deviceId":"other","exportedFileName"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readResults(filepath.Join(dir, Results)); err == nil || !strings.Contains(err.Error(), "more than one device") {
		t.Errorf("two devices: %v", err)
	}
}

func TestReadResultsRefuses(t *testing.T) {
	dir := saved(t, "", nil)
	os.RemoveAll(filepath.Join(dir, Results))
	if _, err := (Backend{}).Run(context.Background(), dir, nil); !errors.Is(err, ErrNoResults) {
		t.Errorf("no results: %v", err)
	}
	dir = saved(t, `{"nodeType":"Test Case","nodeIdentifier":"A/testA()","result":"Passed"}`, map[int][]string{1: {`"n":1,"type":"start","step":"S.1"`}})
	if err := os.WriteFile(filepath.Join(dir, "results/attachments/1.json"), []byte(`{"proofstack":"app-step/v9"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Backend{}).Run(context.Background(), dir, nil); err == nil || !strings.Contains(err.Error(), "app-step/v9") {
		t.Errorf("a newer helper: %v", err)
	}
}

func TestEmitReadsBack(t *testing.T) {
	b, err := os.ReadFile(example + "app/plan.json")
	if err != nil {
		t.Fatal(err)
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	p.Vars = []plan.Var{{Name: "api_token", Secret: true, Value: "hush"}}
	p.Scenarios = append(p.Scenarios, plan.Scenario{ID: "H", Title: "h", Steps: []plan.Step{{ID: "H.1", Kind: plan.KindHTTP, Name: "x", Request: &plan.Request{Method: "GET", URL: "/"}}}})
	files, gaps := Backend{}.Emit(&p)
	if len(gaps) != 1 || gaps[0].Step != "H.1" {
		t.Errorf("gaps %v", gaps)
	}
	dir := t.TempDir()
	for _, f := range files {
		if strings.Contains(string(f.Data), "hush") {
			t.Errorf("%s holds a secret", f.Name)
		}
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Backend{}.Read(dir)
	if err != nil || len(got.Scenarios) != 2 || got.Scenarios[0].Steps[1].App.Test != "TallyTests/testCounting" {
		t.Errorf("%+v %v", got, err)
	}
}

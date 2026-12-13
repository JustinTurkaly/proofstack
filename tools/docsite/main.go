// Command docsite builds the side-by-side docs site: one example feature
// written in every spec format, emitted to every test format, each pair
// with its plan page and a real run's evidence page.
//
//	go run ./tools/docsite -proofstack /tmp/bin/proofstack -o site
//
// The example's API must be running (go run ./examples/mockapi), and plugin
// formats must be on PATH. It exits 1 if a run fails.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

type specFormat struct{ ID, Name, File string }

type testFormat struct{ ID, Name, Note string }

var specs = []specFormat{
	{"ears", "EARS", "spec.md"},
	{"gherkin", "Gherkin", "spec.feature"},
}

var tests = []testFormat{
	{"hurl", "Hurl", "built in"},
	{"curl", "curl", "built in: bash scripts"},
	{"pyhttp", "pyhttp", "plugin: Python, in examples/plugins"},
}

type file struct {
	Name, Body string
	Support    bool // a runtime or config file, shown folded
}

type gap struct{ Scenario, Step, Message string }

type specResult struct {
	specFormat
	Source             string
	Requirements, Scen int
	ir                 json.RawMessage
}

type testResult struct {
	testFormat
	Files               []file
	Gaps                []gap
	Status              string
	Passed, Total, Scen int
	PlanScen, PlanSteps int
}

type pair struct {
	Spec specResult
	Test testResult
}

func main() {
	bin := flag.String("proofstack", "proofstack", "the proofstack binary")
	example := flag.String("example", "examples/campaign-sync", "the example folder: spec.md, spec.feature, ir/plan.json")
	vars := flag.String("vars", "", "vars file for the runs (default EXAMPLE/vars.env)")
	out := flag.String("o", "site", "the site folder to write")
	flag.Parse()
	if *vars == "" {
		*vars = filepath.Join(*example, "vars.env")
	}
	if err := build(*bin, *example, *vars, *out); err != nil {
		fmt.Fprintln(os.Stderr, "docsite:", err)
		os.Exit(1)
	}
}

func build(bin, example, vars, out string) error {
	var ss []specResult
	for _, s := range specs {
		r, err := readSpec(bin, filepath.Join(example, s.File))
		if err != nil {
			return err
		}
		r.specFormat = s
		ss = append(ss, r)
	}
	same := true
	for _, s := range ss[1:] {
		same = same && reflect.DeepEqual(strip(ss[0].ir), strip(s.ir))
	}

	plan := filepath.Join(example, "ir", "plan.json")
	var ts []testResult
	failed := false
	for _, t := range tests {
		r, err := runTest(bin, plan, vars, filepath.Join(out, t.ID))
		if err != nil {
			return fmt.Errorf("%s: %w", t.ID, err)
		}
		r.testFormat = t
		failed = failed || r.Status != "passed"
		ts = append(ts, r)
	}

	if err := os.MkdirAll(filepath.Join(out, "pairs"), 0o755); err != nil {
		return err
	}
	for _, s := range ss {
		for _, t := range ts {
			if err := write(filepath.Join(out, "pairs", s.ID+"-"+t.ID+".html"), pairPage, pair{s, t}); err != nil {
				return err
			}
		}
	}
	err := write(filepath.Join(out, "index.html"), indexPage, map[string]any{
		"Title": filepath.Base(example), "Specs": ss, "Tests": ts, "SameSpec": same,
	})
	if err != nil {
		return err
	}
	fmt.Printf("wrote %s: %d spec formats x %d test formats\n", out, len(ss), len(ts))
	if failed {
		return errors.New("a run did not pass; see its evidence page")
	}
	return nil
}

// readSpec reads one spec file into Spec IR.
func readSpec(bin, path string) (specResult, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return specResult{}, err
	}
	raw, err := proofstack(bin, nil, "--json", "spec", "read", "--strict", path)
	if err != nil {
		return specResult{}, err
	}
	var doc struct {
		Requirements []json.RawMessage `json:"requirements"`
		Scenarios    []json.RawMessage `json:"scenarios"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return specResult{}, err
	}
	return specResult{Source: string(src), Requirements: len(doc.Requirements), Scen: len(doc.Scenarios), ir: raw}, nil
}

// strip drops the fields that name the source file, so two specs written
// in different formats compare equal when they say the same thing.
func strip(raw json.RawMessage) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	delete(m, "source")
	dropLines(m)
	return m
}

// dropLines removes every "line" field, since the same requirement sits on a
// different line in each spec file.
func dropLines(v any) {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "line")
		for _, x := range v {
			dropLines(x)
		}
	case []any:
		for _, x := range v {
			dropLines(x)
		}
	}
}

// runTest emits the plan in one test format, then writes its plan page and
// runs it for the evidence page.
func runTest(bin, plan, vars, dir string) (testResult, error) {
	var r testResult
	tmp, err := os.MkdirTemp("", "docsite-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(tmp)
	tests := filepath.Join(tmp, "tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return r, err
	}

	// Emit exits 2 when the format can't write some steps; that's shown, not hidden.
	raw, err := proofstack(bin, []int{2}, "--json", "emit", "--to", filepath.Base(dir), "-o", tests, plan)
	if err != nil {
		return r, err
	}
	var emitted struct {
		Gaps  []gap `json:"gaps"`
		Error *struct {
			Message, Fix string
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &emitted); err != nil {
		return r, err
	}
	if e := emitted.Error; e != nil { // exit 2 is also bad input
		return r, fmt.Errorf("emit --to %s: %s (%s)", filepath.Base(dir), e.Message, e.Fix)
	}
	r.Gaps = emitted.Gaps
	if r.Files, err = readFiles(tests); err != nil {
		return r, err
	}

	raw, err = proofstack(bin, nil, "--json", "plan", "-o", filepath.Join(dir, "plan.html"), tests)
	if err != nil {
		return r, err
	}
	var page struct {
		Scenarios int `json:"scenarios"`
		Steps     int `json:"steps"`
	}
	_ = json.Unmarshal(raw, &page)
	r.PlanScen, r.PlanSteps = page.Scenarios, page.Steps

	// Run exits 1 when a test fails; the evidence page is still written.
	if _, err := proofstack(bin, []int{1}, "run", "--vars", vars, "-o", filepath.Join(dir, "run.json"), "--html", filepath.Join(dir, "evidence.html"), tests); err != nil {
		return r, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return r, err
	}
	var run struct {
		Status    string            `json:"status"`
		Scenarios []json.RawMessage `json:"scenarios"`
		Summary   map[string]int    `json:"summary"`
	}
	if err := json.Unmarshal(b, &run); err != nil {
		return r, err
	}
	r.Status, r.Scen, r.Passed = run.Status, len(run.Scenarios), run.Summary["passed"]
	for _, n := range run.Summary {
		r.Total += n
	}
	return r, nil
}

// readFiles reads the emitted test files, test files first.
func readFiles(dir string) ([]file, error) {
	var fs []file
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		if strings.HasPrefix(d.Name(), ".") || d.Name() == "__pycache__" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		support := strings.HasSuffix(name, ".json") || strings.Contains(name, "runtime") || name == "proofstack.sh"
		fs = append(fs, file{Name: filepath.ToSlash(name), Body: string(b), Support: support})
		return nil
	})
	sort.SliceStable(fs, func(i, j int) bool { return !fs[i].Support && fs[j].Support })
	return fs, err
}

// proofstack runs the CLI and returns stdout. Exit codes in ok are accepted.
func proofstack(bin string, ok []int, args ...string) ([]byte, error) {
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		for _, c := range ok {
			if exit.ExitCode() == c {
				return stdout.Bytes(), nil
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("proofstack %s: %v\n%s%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.Bytes(), nil
}

func write(path string, t *template.Template, data any) error {
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

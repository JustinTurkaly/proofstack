package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestEnvGroups(t *testing.T) {
	p := &plan.Plan{Requires: &plan.Requires{UnderTest: []any{"api"}, Dataset: "two", Modes: map[string]string{"cache": "stub"}},
		Scenarios: []plan.Scenario{
			{ID: "A"},
			{ID: "B", Requires: &plan.Requires{Dataset: "five"}},
			{ID: "C"},
			{ID: "D", Requires: &plan.Requires{Modes: map[string]string{"prices": "real"}}},
			{ID: "E", Requires: &plan.Requires{Dataset: "two"}}, // the same as the plan's
		}}
	g := envGroups(p)
	var got [][]string
	for _, x := range g {
		got = append(got, x.scenarios)
	}
	want := [][]string{{"A", "C", "E"}, {"B"}, {"D"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups %v, want %v", got, want)
	}
	if g[1].req.Dataset != "five" || g[1].req.Modes["cache"] != "stub" {
		t.Errorf("B's environment lost the plan's parts: %+v", g[1].req)
	}
	if g[2].req.Modes["cache"] != "stub" || g[2].req.Modes["prices"] != "real" || g[2].req.Dataset != "two" {
		t.Errorf("D's modes aren't laid over the plan's: %+v", g[2].req)
	}
	if p.Requires.Modes["prices"] != "" {
		t.Error("merging changed the plan's own modes")
	}
}

func TestPartFolderAndMerge(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"01-a.sh", "02-b.sh", "proofstack.sh", "proofstack.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(dir, ".proofstack"), 0o755)
	os.WriteFile(filepath.Join(dir, ".proofstack", "run.json"), []byte("{}"), 0o644)
	p := &plan.Plan{Scenarios: []plan.Scenario{
		{ID: "A", Source: &plan.Source{File: "01-a.sh"}},
		{ID: "B", Source: &plan.Source{File: "02-b.sh"}},
	}}
	part, err := partFolder(dir, p, []string{"B"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(part)
	var names []string
	entries, _ := os.ReadDir(part)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"02-b.sh", "proofstack.json", "proofstack.sh"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("part folder has %v, want %v", names, want)
	}
	if st, _ := os.Stat(filepath.Join(part, "02-b.sh")); st.Mode().Perm() != 0o755 {
		t.Errorf("a script lost its mode: %v", st.Mode())
	}

	step := func(s string) []run.Step { return []run.Step{{ID: "x", Status: s}} }
	a := &folderRun{report: &run.Report{DurationMs: 3, Scenarios: []run.Scenario{{ID: "A", Steps: step(run.Passed)}}}, secrets: []string{"s1"}}
	// A part folder's hurl file with no scenario line comes back as SC-1:
	// it is matched to its group by position.
	b := &folderRun{report: &run.Report{DurationMs: 4, Scenarios: []run.Scenario{{ID: "SC-1", Steps: step(run.Failed)}}}, secrets: []string{"s2"}}
	m := mergeRuns(p, []*folderRun{b, a}, [][]string{{"B"}, {"A"}})
	if m.report.Scenarios[0].ID != "A" || m.report.Scenarios[1].ID != "B" {
		t.Errorf("scenarios not in plan order: %v", m.report.Scenarios)
	}
	if m.report.Status != run.Failed || m.report.Summary.Passed != 1 || m.report.Summary.Failed != 1 || m.report.DurationMs != 7 {
		t.Errorf("roll-up is off: %s %+v %d", m.report.Status, m.report.Summary, m.report.DurationMs)
	}
	if len(m.secrets) != 2 {
		t.Errorf("secrets %v", m.secrets)
	}

	st := stoppedRest(p, []*folderRun{a}, [][]string{{"A"}}, []string{"B"}, "the environment isn't healthy: prices (failed)")
	if len(st.report.Scenarios) != 2 || st.report.Scenarios[1].ID != "B" || st.report.Scenarios[1].Status != run.Errored {
		t.Fatalf("the scenario that didn't run isn't marked: %+v", st.report.Scenarios)
	}
	if st.report.Status != run.Errored {
		t.Errorf("a run with a stopped scenario reads %s", st.report.Status)
	}
}

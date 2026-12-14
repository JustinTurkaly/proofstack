package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func writeShots(t *testing.T, lines string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("png"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if lines != "" {
		if err := os.WriteFile(filepath.Join(dir, ShotsFile), []byte(lines), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadShots(t *testing.T) {
	if shots, err := ReadShots(t.TempDir()); shots != nil || err != nil {
		t.Errorf("no list: %v, %v; want nothing and no error", shots, err)
	}
	dir := writeShots(t, `{"scenario":"SC-1","step":"SC-1.1","status":"passed","file":"a.png","caption":"SC-1 · Open"}

{"scenario":"SC-1","step":"SC-1.2","status":"passed","file":"never-written.png"}
{"scenario":"SC-1","step":"SC-1.3","status":"failed","file":"b.png","masked":2}
`, "a.png", "b.png")
	shots, err := ReadShots(dir)
	if err != nil || len(shots) != 2 || shots[0].Caption != "SC-1 · Open" || shots[1].Masked != 2 {
		t.Errorf("got %+v, %v; want the two pictures that exist, in order", shots, err)
	}
	for _, name := range []string{"../a.png", "/etc/passwd", "a.gif", ".hidden.png"} {
		dir := writeShots(t, `{"scenario":"SC-1","step":"SC-1.1","file":"`+name+`"}`+"\n")
		if _, err := ReadShots(dir); err == nil || !strings.Contains(err.Error(), "PNG files in the record folder") {
			t.Errorf("%q: %v, want it refused", name, err)
		}
	}
	if _, err := ReadShots(writeShots(t, "not json\n")); err == nil {
		t.Error("a bad line should be an error")
	}
}

func TestClip(t *testing.T) {
	shots := []Shot{
		{Step: "SC-1.1", Status: run.Passed, File: "1.png"},
		{Step: "SC-1.2", Status: run.Passed, File: "2.png"},
		{Step: "SC-1.3", Status: run.Passed, File: "3.png"},
		{Step: "SC-1.4", Status: run.Failed, File: "4.png"},
	}
	unmarked := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1"}, {ID: "SC-1.2"}, {ID: "SC-1.3"}, {ID: "SC-1.4"}}}}}
	got := Clip(shots, unmarked)
	want := []Frame{{File: "1.png", MS: holdKey, Key: true}, {File: "2.png", MS: uiHoldRoutine}, {File: "3.png", MS: uiHoldRoutine}, {File: "4.png", MS: holdFailed, Key: true}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("unmarked plan, frame %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	marked := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1"}, {ID: "SC-1.2", Critical: true}, {ID: "SC-1.3"}, {ID: "SC-1.4"}}}}}
	got = Clip(shots, marked)
	if got[0].MS != uiHoldFirst || got[0].Key || got[1].MS != holdKey || !got[1].Key || got[3].MS != holdFailed {
		t.Errorf("marked plan: %+v; want the first screen in passing, SC-1.2 key, SC-1.4 failed", got)
	}
}

func TestByScenario(t *testing.T) {
	r := &run.Report{Scenarios: []run.Scenario{{ID: "SC-2"}, {ID: "SC-1"}}}
	g := ByScenario([]Shot{{Scenario: "SC-1", File: "a"}, {Scenario: "SC-9", File: "x"}, {Scenario: "SC-2", File: "b"}, {Scenario: "SC-1", File: "c"}}, r)
	if len(g) != 2 || len(g[0]) != 1 || g[0][0].File != "b" || len(g[1]) != 2 || g[1][1].File != "c" {
		t.Errorf("got %+v; want SC-2 then SC-1, in the report's order, and SC-9 left out", g)
	}
}

// A scenario with no key step still keeps its first screen over the cap.
func TestClipKeepsAFirstScreen(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{
		{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1", Critical: true}}},
		{ID: "SC-2", Steps: []plan.Step{{ID: "SC-2.1"}, {ID: "SC-2.2"}}},
	}}
	got := Clip([]Shot{{Step: "SC-2.1", Status: run.Passed, File: "1.png"}, {Step: "SC-2.2", Status: run.Passed, File: "2.png"}}, p)
	if !got[0].Key || got[0].MS != uiHoldFirst || got[1].Key {
		t.Errorf("got %+v; want only the first screen kept, still shown in passing", got)
	}
}

// Pictures taken during a step show for their own time and are never key;
// the first step's own picture still counts as the first screen.
func TestClipMotion(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1"}, {ID: "SC-1.2"}}}}}
	got := Clip([]Shot{
		{Step: "SC-1.1", Status: "running", File: "m1.png", MS: 40},
		{Step: "SC-1.1", Status: run.Passed, File: "1.png"},
		{Step: "SC-1.2", Status: "running", File: "m2.png", MS: 5},
		{Step: "SC-1.2", Status: "running", File: "m3.png", MS: 99999},
		{Step: "SC-1.2", Status: run.Passed, File: "2.png"},
	}, p)
	want := []Frame{
		{File: "m1.png", MS: 40, Motion: true}, {File: "1.png", MS: holdKey, Key: true},
		{File: "m2.png", MS: motionMin, Motion: true}, {File: "m3.png", MS: motionMax, Motion: true}, {File: "2.png", MS: uiHoldRoutine},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("frame %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

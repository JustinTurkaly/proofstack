package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// replayFolder makes a test folder with a saved run whose SC-1.1 links to
// a recorded request of three stops.
func replayFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	rp := &replay.Replay{Schema: replay.Schema, Service: "demo", Module: "example.com/demo", Requests: []replay.Request{{
		Seq: 1, Step: "SC-1.1", MatchedBy: replay.ByPath, Method: "POST", Path: "/orders", DurationMs: 5,
		Stops: []replay.Stop{
			{N: 0, Func: "main.create", File: "main.go", Line: 10, Vars: []replay.Var{{Name: "token", Value: run.Masked, Masked: true}}},
			{N: 1, Func: "main.price", File: "main.go", Line: 20, Depth: 1, Vars: []replay.Var{{Name: "qty", Value: "3"}}},
			{N: 2, Func: "main.create", File: "main.go", Line: 11},
		}}},
		Sources: map[string]*replay.Source{"main.go": {First: 10, Lines: []string{"func create() {", "\treturn"}}},
	}
	if err := replay.Write(filepath.Join(dir, ".proofstack", "replay", "demo.json"), rp); err != nil {
		t.Fatal(err)
	}
	r := run.Report{Schema: run.Schema, Status: run.Passed, Scenarios: []run.Scenario{{ID: "SC-1", Status: run.Passed, Steps: []run.Step{
		{ID: "SC-1.1", Name: "Order", Status: run.Passed, Replay: &run.ReplayRef{Service: "demo", File: ".proofstack/replay/demo.json", Seq: 1, Stops: 3}},
		{ID: "SC-1.2", Name: "Health", Status: run.Passed},
	}}}}
	b, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(dir, ".proofstack", "run.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReplayShow(t *testing.T) {
	dir := replayFolder(t)
	code, out, errOut := call("--json", "replay", "show", dir, "SC-1.1")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	var doc struct {
		Service    string          `json:"service"`
		Step       string          `json:"step"`
		TotalStops int             `json:"total_stops"`
		Request    replay.Request  `json:"request"`
		Sources    json.RawMessage `json:"sources"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err, out)
	}
	if doc.Service != "demo" || doc.Step != "SC-1.1" || doc.TotalStops != 3 || len(doc.Request.Stops) != 3 || doc.Request.Path != "/orders" {
		t.Errorf("doc: %+v", doc)
	}

	code, out, _ = call("replay", "show", "--from", "1", "--limit", "1", dir, "SC-1.1")
	if code != 0 || !strings.Contains(out, "main.price") || strings.Contains(out, "main.create main.go:10") || !strings.Contains(out, "qty=3") {
		t.Errorf("text, from 1, limit 1: exit %d\n%s", code, out)
	}
	_, out, _ = call("replay", "show", dir, "SC-1.1")
	if !strings.Contains(out, "token=••••") {
		t.Errorf("text should show the masked token:\n%s", out)
	}
}

func TestReplayShowErrors(t *testing.T) {
	dir := replayFolder(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"replay", "show", dir, "SC-1.2"}, "no replay"},
		{[]string{"replay", "show", dir, "SC-9.9"}, "SC-9.9"},
		{[]string{"replay", "show", dir}, "DIR and STEP"},
		{[]string{"replay", "list", dir, "SC-1.1"}, "show"},
		{[]string{"run", "--replay", "demo=10.0.0.5:2345", dir}, "loopback"},
		{[]string{"run", "--replay", "nothing", dir}, "SERVICE="},
	} {
		code, out, errOut := call(append([]string{"--json"}, c.args...)...)
		if code != 2 || !strings.Contains(out+errOut, c.want) {
			t.Errorf("%v: exit %d, want 2 and %q in:\n%s%s", c.args, code, c.want, out, errOut)
		}
	}
}

func TestCodeLoc(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "svc", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs := filepath.ToSlash(filepath.Join(root, "svc", "main.go"))
	if got := codeLoc("", "svc/main.go", 7, true); got != "svc/main.go:7" {
		t.Errorf("no root: %q", got)
	}
	if got := codeLoc(root, "gone.go", 7, true); got != "gone.go:7" {
		t.Errorf("missing file: %q", got)
	}
	if got := codeLoc(root, "svc/main.go", 7, false); got != abs+":7" {
		t.Errorf("not a terminal: %q, want %q", got, abs+":7")
	}
	t.Setenv("PROOFSTACK_EDITOR", "")
	want := "\x1b]8;;vscode://file" + abs + ":7\x1b\\" + abs + ":7\x1b]8;;\x1b\\"
	if got := codeLoc(root, "svc/main.go", 7, true); got != want {
		t.Errorf("terminal: %q, want %q", got, want)
	}
	t.Setenv("PROOFSTACK_EDITOR", "none")
	if got := codeLoc(root, "svc/main.go", 7, true); got != abs+":7" {
		t.Errorf("no editor: %q", got)
	}
}

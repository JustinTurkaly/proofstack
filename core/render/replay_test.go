package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func replayRun(t *testing.T, stops int, value string) (*run.Report, string) {
	t.Helper()
	dir := t.TempDir()
	req := replay.Request{Seq: 1, Method: "POST", Path: "/orders", DurationMs: 12}
	for i := 0; i < stops; i++ {
		req.Stops = append(req.Stops, replay.Stop{N: i, Func: "main.price", File: "main.go", Line: 10 + i%3,
			Vars: []replay.Var{{Name: "note", Value: value}, {Name: "token", Value: run.Masked, Masked: true}}})
	}
	rp := &replay.Replay{Schema: replay.Schema, Service: "demo", Module: "example.com/demo", Requests: []replay.Request{req},
		Sources: map[string]*replay.Source{"main.go": {First: 8, Lines: []string{"a", "b", "c", "d", "e", "f"}}}}
	if err := replay.Write(filepath.Join(dir, ".proofstack", "replay", "demo.json"), rp); err != nil {
		t.Fatal(err)
	}
	r := failingRun()
	r.Scenarios[0].Steps[0].Replay = &run.ReplayRef{Service: "demo", File: ".proofstack/replay/demo.json", Seq: 1, Stops: stops}
	return r, dir
}

func TestEvidenceReplay(t *testing.T) {
	r, dir := replayRun(t, 4, `"</script><b>x</b>"`)
	out, err := EvidencePage(r, nil, nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{
		`class="pane rp" data-step="SC-1.1"`,
		`Code it ran · demo · 4 steps · 12ms`,
		`<script type="application/json" id="ps-replays">`,
		`proofstack --json replay show DIR SC-1.1`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	// a value can't end the data script early
	data := page[strings.Index(page, `id="ps-replays">`):]
	data = data[:strings.Index(data, "</script>")]
	if strings.Contains(data, "<b>") || !strings.Contains(data, `\u003c/script\u003e`) {
		t.Errorf("value not escaped in the data script: %s", data)
	}
	if strings.Count(page, `data-step=`) != 1 {
		t.Errorf("want one replay pane, got %d", strings.Count(page, `data-step=`))
	}
}

func TestEvidenceWithoutReplayHasNoScript(t *testing.T) {
	out, err := EvidencePage(failingRun(), nil, nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "<script") {
		t.Error("a page with no replays has a script")
	}
}

func TestEvidenceReplayNotes(t *testing.T) {
	r, dir := replayRun(t, 2, "x")
	r.Scenarios[0].Steps[1].Replay = &run.ReplayRef{Service: "demo", File: "../outside.json", Seq: 1, Stops: 2}
	r.Scenarios[1].Steps[0].Replay = &run.ReplayRef{Service: "demo", File: ".proofstack/replay/demo.json", Seq: 9, Stops: 2}
	out, err := EvidencePage(r, nil, nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"outside the test folder", "Request 9 is not in .proofstack/replay/demo.json."} {
		if !strings.Contains(string(out), want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

func TestEvidenceReplayBudget(t *testing.T) {
	stops := MaxReplayBytes/1000 + 50
	r, dir := replayRun(t, stops, strings.Repeat("v", 1000))
	out, err := EvidencePage(r, nil, nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > MaxReplayBytes+200<<10 {
		t.Errorf("page is %d bytes, over the replay budget", len(out))
	}
	if !strings.Contains(string(out), fmt.Sprintf("of %d steps; the rest are in .proofstack/replay/demo.json", stops)) {
		t.Error("no note that the page cut the replay short")
	}
	if _, err := os.Stat(filepath.Join(dir, ".proofstack", "replay", "demo.json")); err != nil {
		t.Fatal(err)
	}
}

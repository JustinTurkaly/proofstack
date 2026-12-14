package record

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func report() *run.Report {
	return &run.Report{
		Plan:    run.PlanRef{Title: "Campaign sync", Ticket: "DEMO-1"},
		Summary: run.Summary{Passed: 3, Failed: 1},
		Scenarios: []run.Scenario{
			{ID: "SC-1", Title: "Happy path", Steps: []run.Step{
				{ID: "SC-1.1", Name: "Create", Status: run.Passed},
				{ID: "SC-1.2", Name: "Wait", Status: run.Passed},
				{ID: "SC-1.3", Name: "Check partner", Status: run.Passed},
			}},
			{ID: "SC-2", Title: "Bad budget", Steps: []run.Step{
				{ID: "SC-2.1", Name: "Send -5", Status: run.Failed},
			}},
		},
	}
}

// opened lists the steps the storyboard opens, in order.
func opened(acts []Action) []string {
	var out []string
	for _, a := range acts {
		if a.Do == "open" {
			out = append(out, a.Target)
		}
	}
	return out
}

func TestWalkthroughKeySteps(t *testing.T) {
	// Nothing marked critical: each scenario's first step, and failures.
	got := opened(Walkthrough(report(), &plan.Plan{}))
	if want := "SC-1.1 SC-2.1"; strings.Join(got, " ") != want {
		t.Errorf("opened %v, want %s", got, want)
	}
	// A critical step replaces the first-step rule; failures still open.
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1"}, {ID: "SC-1.3", Critical: true}}}}}
	if got := opened(Walkthrough(report(), p)); strings.Join(got, " ") != "SC-1.3 SC-2.1" {
		t.Errorf("with SC-1.3 critical, opened %v", got)
	}
	// A critical scenario opens all its steps.
	p = &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Critical: true, Steps: []plan.Step{{ID: "SC-1.1"}, {ID: "SC-1.2"}, {ID: "SC-1.3"}}}}}
	if got := opened(Walkthrough(report(), p)); strings.Join(got, " ") != "SC-1.1 SC-1.2 SC-1.3 SC-2.1" {
		t.Errorf("with SC-1 critical, opened %v", got)
	}
}

func TestWalkthroughHoldsFailuresLongest(t *testing.T) {
	acts := Walkthrough(report(), nil)
	hold := map[string]int{}
	var last string
	for _, a := range acts {
		switch a.Do {
		case "scroll":
			last = a.Target
		case "top":
			last = ""
		}
		if a.Do == "hold" && last != "" {
			hold[last] = a.MS
		}
	}
	if !(hold["SC-2.1"] > hold["SC-1.1"] && hold["SC-1.1"] > hold["SC-1.2"]) {
		t.Errorf("holds %v: want failed > key > routine", hold)
	}
	if got := intro(report()); !strings.Contains(got, "1 of 4 steps failed") {
		t.Errorf("intro %q", got)
	}
	if Duration(acts) < 10000 {
		t.Errorf("duration %dms seems too short to read", Duration(acts))
	}
}

func writeFrames(t *testing.T, dir string, n int) []Frame {
	t.Helper()
	var fs []Frame
	for i := 0; i < n; i++ {
		img := image.NewRGBA(image.Rect(0, 0, Width, Height))
		c := color.RGBA{uint8(20 * i), 40, 90, 255}
		for y := 0; y < Height; y++ {
			for x := 0; x < Width; x++ {
				img.Set(x, y, c)
			}
		}
		name := fmt.Sprintf("f%04d.png", i+1)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		fs = append(fs, Frame{File: name, MS: 200 + 300*i})
	}
	return fs
}

func TestEncodeGIF(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	frames := writeFrames(t, dir, 3)
	dest := filepath.Join(dir, "out", "walkthrough.gif")
	enc, err := Encode(context.Background(), frames, dir, GIF, dest, 0)
	if err != nil {
		t.Fatal(err)
	}
	if enc.Path != dest || enc.Note != "" || enc.Frames != 3 || enc.DurationMs != 200+500+800 {
		t.Fatalf("got %+v", enc)
	}
	f, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if g.Config.Width != 960 {
		t.Errorf("width %d, want 960", g.Config.Width)
	}
	var cs int
	for _, d := range g.Delay {
		cs += d
	}
	if cs < 140 || cs > 160 { // 1.5s in hundredths, give or take a frame
		t.Errorf("plays %d hundredths of a second, want about 150 (delays %v)", cs, g.Delay)
	}
}

func TestEncodeDropsOverCap(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	frames := writeFrames(t, dir, 2)
	dest := filepath.Join(dir, "walkthrough.gif")
	enc, err := Encode(context.Background(), frames, dir, GIF, dest, 10)
	if err != nil {
		t.Fatal(err)
	}
	if enc.Path != "" || !strings.HasPrefix(enc.Note, "dropped") {
		t.Fatalf("got %+v, want dropped", enc)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("wrote %s anyway", dest)
	}
}

func TestEncodePNGKeepsKeyFramesOverCap(t *testing.T) {
	dir := t.TempDir()
	frames := writeFrames(t, dir, 3) // 200, 500, 800 ms
	fi, _ := os.Stat(filepath.Join(dir, frames[0].File))
	dest := filepath.Join(dir, "shots")
	enc, err := Encode(context.Background(), frames, dir, PNG, dest, 2*fi.Size()+fi.Size()/2)
	if err != nil {
		t.Fatal(err)
	}
	if enc.Frames != 2 || !strings.HasPrefix(enc.Note, "kept the 2 key") {
		t.Fatalf("got %+v", enc)
	}
	names, _ := filepath.Glob(filepath.Join(dest, "*.png"))
	if len(names) != 2 || filepath.Base(names[0]) != "001.png" {
		t.Errorf("wrote %v", names)
	}
}

func TestPlayRejectsFramesOutsideTheFolder(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "player")
	out, _ := json.Marshal(playResult{Frames: []Frame{{File: "../../etc/passwd.png", MS: 100}}})
	script := "#!/bin/sh\ncat > /dev/null\necho '" + string(out) + "'\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Play(context.Background(), fake, filepath.Join(dir, "page.html"), dir, nil)
	if err == nil || !strings.Contains(err.Error(), "frames must be PNG files") {
		t.Fatalf("err = %v", err)
	}
}

func TestPlayMissingBrowserIsMissingTool(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "player")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho 'chromium is not installed' >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Play(context.Background(), fake, filepath.Join(dir, "page.html"), dir, nil)
	if err == nil || !strings.Contains(err.Error(), "chromium is not installed") {
		t.Fatalf("err = %v", err)
	}
}

// A UI clip marks its key frames, and over the cap those are what PNG keeps,
// however long the others show.
func TestEncodePNGKeepsMarkedFramesOverCap(t *testing.T) {
	dir := t.TempDir()
	frames := writeFrames(t, dir, 3)
	for i := range frames {
		frames[i].MS = 900
	}
	frames[1].Key = true
	fi, _ := os.Stat(filepath.Join(dir, frames[0].File))
	dest := filepath.Join(dir, "shots")
	enc, err := Encode(context.Background(), frames, dir, PNG, dest, 2*fi.Size()+fi.Size()/2)
	if err != nil {
		t.Fatal(err)
	}
	if enc.Frames != 1 || !strings.HasPrefix(enc.Note, "kept the 1 key") {
		t.Fatalf("got %+v", enc)
	}
}

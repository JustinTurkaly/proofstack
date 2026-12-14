package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRecorder puts a stand-in for the Playwright adapter on
// PROOFSTACK_RECORDER: it saves the storyboard it was given to
// storyboard.json in dir and answers with two frames.
func fakeRecorder(t *testing.T, dir string) {
	t.Helper()
	frame := filepath.Join(dir, "frame.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 40))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(3, 3, color.White)
	f, err := os.Create(frame)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	script := fmt.Sprintf(`#!/bin/sh
[ "$1" = record ] || exit 2
cat > %[1]q
out=$(jq -r .out %[1]q)
cp %[2]q "$out/f0001.png" && cp %[2]q "$out/f0002.png"
echo '{"frames":[{"file":"f0001.png","ms":600},{"file":"f0002.png","ms":900}]}'
`, filepath.Join(dir, "storyboard.json"), frame)
	rec := filepath.Join(dir, "fake-recorder")
	if err := os.WriteFile(rec, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROOFSTACK_RECORDER", rec)
}

// HONEY-179: run --record films the evidence page, saves the recording
// beside the run, lists it in the Run IR and puts it in the evidence page.
func TestRunRecord(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("needs %s", tool)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"state":"DONE"}`))
	}))
	defer srv.Close()
	tmp := t.TempDir()
	planJSON := filepath.Join(tmp, "plan.json")
	plan := fmt.Sprintf(`{"schema":"proofstack.plan/v1","title":"Job","vars":[{"name":"base_url","value":%q}],
"scenarios":[{"id":"SC-1","title":"Check the job","steps":[
 {"id":"SC-1.1","kind":"http","name":"Start the job","request":{"method":"GET","url":"{{base_url}}/job"}},
 {"id":"SC-1.2","kind":"http","name":"Job says DONE","critical":true,"request":{"method":"GET","url":"{{base_url}}/job"},
  "expect":[{"subject":"json","path":"$.state","op":"equals","value":"DONE"}]}]}]}`, srv.URL)
	if err := os.WriteFile(planJSON, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "curl")
	if code, out, _ := call("--json", "emit", "--to", "curl", "-o", dir, planJSON); code != 0 {
		t.Fatalf("emit exited %d:\n%s", code, out)
	}
	fakeRecorder(t, tmp)

	t.Run("png", func(t *testing.T) {
		code, out, errOut := call("--json", "run", "--record", "png", dir)
		if code != 0 {
			t.Fatalf("run --record png exited %d:\n%s\n%s", code, out, errOut)
		}
		var board []map[string]any
		b, _ := os.ReadFile(filepath.Join(tmp, "storyboard.json"))
		var req struct {
			Page    string           `json:"page"`
			Actions []map[string]any `json:"actions"`
		}
		if err := json.Unmarshal(b, &req); err != nil {
			t.Fatalf("the recorder got no storyboard: %v", err)
		}
		board = req.Actions
		if req.Page != filepath.Join(dir, ".proofstack", "evidence.html") {
			t.Errorf("the recorder filmed %s, want the evidence page in .proofstack", req.Page)
		}
		var opened []string
		for _, a := range board {
			if a["do"] == "open" {
				opened = append(opened, a["target"].(string))
			}
		}
		if strings.Join(opened, ",") != "SC-1.2" {
			t.Errorf("opened %v, want only the critical step SC-1.2", opened)
		}
		for _, name := range []string{"001.png", "002.png"} {
			if _, err := os.Stat(filepath.Join(dir, ".proofstack", "recordings", "walkthrough", name)); err != nil {
				t.Errorf("no %s in the png recording: %v", name, err)
			}
		}
		page, _ := os.ReadFile(filepath.Join(dir, ".proofstack", "evidence.html"))
		if !strings.Contains(string(page), `id="scenario-SC-1"`) || !strings.Contains(string(page), ".proofstack/recordings/walkthrough") {
			t.Errorf("the evidence page should anchor the scenario and name the recording")
		}
	})

	t.Run("gif", func(t *testing.T) {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Skip("needs ffmpeg")
		}
		html := filepath.Join(tmp, "evidence.html")
		code, out, errOut := call("--json", "run", "--record", "gif", "--html", html, dir)
		if code != 0 {
			t.Fatalf("run --record gif exited %d:\n%s\n%s", code, out, errOut)
		}
		recs := oneJSON(t, out)["recordings"].([]any)
		rec := recs[0].(map[string]any)
		if rec["kind"] != "evidence" || rec["format"] != "gif" || rec["path"] != ".proofstack/recordings/walkthrough.gif" || rec["duration_ms"] != 1500.0 {
			t.Errorf("recording: %v", rec)
		}
		// The saved run reads back through the schema, recording and all.
		again := filepath.Join(tmp, "again.html")
		if code, out, _ := call("--json", "evidence", "--plan", dir, "-o", again, filepath.Join(dir, ".proofstack", "run.json")); code != 0 {
			t.Errorf("evidence on the saved run: exit %d\n%s", code, out)
		} else if b, _ := os.ReadFile(again); !strings.Contains(string(b), "Recorded walkthrough") {
			t.Errorf("a page drawn from the saved run should show the recording")
		}
		page, _ := os.ReadFile(html)
		if !strings.Contains(string(page), `src="data:image/gif;base64,`) {
			t.Errorf("the GIF is not in the evidence page")
		}
	})

	t.Run("refused", func(t *testing.T) {
		for _, args := range [][]string{
			{"run", "--record", "webm", dir},
			{"run", "--record", "gif", "--record-max-mb", "0", dir},
		} {
			if code, out, _ := call(append([]string{"--json"}, args...)...); code != 2 {
				t.Errorf("%v: exit %d, want 2\n%s", args, code, out)
			}
		}
		t.Setenv("PROOFSTACK_RECORDER", filepath.Join(tmp, "no-such-recorder"))
		code, out, _ := call("--json", "run", "--record", "gif", dir)
		// One answer: the run, with why it wasn't recorded.
		if doc := oneJSON(t, out); code != 3 || doc["status"] != "passed" || !strings.Contains(fmt.Sprint(doc["recording_error"]), "Playwright adapter") {
			t.Errorf("run with no recorder: exit %d, want 3 and one answer\n%s", code, out)
		}
		if strings.Count(out, `"status"`) != 1 {
			t.Errorf("run with no recorder printed more than one answer:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join(dir, ".proofstack", "run.json")); err != nil {
			t.Errorf("the run should still be saved: %v", err)
		}
	})
}

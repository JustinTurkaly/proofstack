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

	"github.com/JustinTurkaly/proofstack/core/run"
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

// fakeUIPlugin puts proofstack-uirec on PATH: a stand-in for a browser back
// end that, when the run is recorded, takes a screenshot after each step.
// It saves the secret names it was told to secret-names.json in tmp, and
// writes the lines of shots (frames.jsonl) as given.
func fakeUIPlugin(t *testing.T, tmp, shots string) string {
	t.Helper()
	fakeRecorder(t, tmp) // for frame.png, and the evidence fallback
	ir := `{"schema":"proofstack.plan/v1","title":"Shop","vars":[{"name":"base_url","value":"http://localhost:9"},{"name":"code","secret":true}],
"scenarios":[{"id":"SC-1","title":"Place an order","steps":[
 {"id":"SC-1.1","kind":"ui","name":"Open the form","ui":{"action":"goto","url":"{{base_url}}/form"}},
 {"id":"SC-1.2","kind":"ui","name":"Type the code","ui":{"action":"fill","target":{"role":"textbox","name":"Code"},"value":"{{code}}"}},
 {"id":"SC-1.3","kind":"ui","name":"Send","critical":true,"ui":{"action":"press","value":"Enter"}}]},
 {"id":"SC-2","title":"Clear it","steps":[{"id":"SC-2.1","kind":"ui","name":"Open the form","ui":{"action":"goto","url":"{{base_url}}/form"}}]}]}`
	report := `{"schema":"proofstack.run/v1","plan":{"title":"Shop"},"format":"uirec","started_at":"2026-12-14T00:00:00Z","duration_ms":10,"status":"failed",
"summary":{"passed":3,"failed":1,"skipped":0,"errored":0},"scenarios":[
 {"id":"SC-1","title":"Place an order","status":"failed","duration_ms":5,"steps":[
  {"id":"SC-1.1","name":"Open the form","status":"passed","duration_ms":1},
  {"id":"SC-1.2","name":"Type the code","status":"passed","duration_ms":1},
  {"id":"SC-1.3","name":"Send","status":"failed","duration_ms":1,"expects":[{"subject":"element","path":"#out","op":"equals","expected":"Hi","actual":"Bye","status":"failed"}]}]},
 {"id":"SC-2","title":"Clear it","status":"passed","duration_ms":5,"steps":[{"id":"SC-2.1","name":"Open the form","status":"passed","duration_ms":1}]}]}`
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(tmp, "ir.json"):     ir,
		filepath.Join(tmp, "report.json"): report,
		filepath.Join(tmp, "shots.jsonl"): shots,
	}
	for path, data := range files {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := fmt.Sprintf(`#!/bin/sh
case "$1" in
caps) echo '{"protocol":1,"caps":{"kinds":["ui"]}}';;
parse) cat %[1]q;;
run)
  cat > /dev/null
  if [ -n "$PROOFSTACK_RECORD_DIR" ]; then
    printf '%%s' "$PROOFSTACK_SECRET_VARS" > %[2]q
    for f in sc-1-sc-1-1.png sc-1-sc-1-2.png sc-1-sc-1-3.png sc-2-sc-2-1.png; do cp %[3]q "$PROOFSTACK_RECORD_DIR/$f"; done
    cp %[4]q "$PROOFSTACK_RECORD_DIR/frames.jsonl"
  fi
  cat %[5]q;;
esac
`, filepath.Join(tmp, "ir.json"), filepath.Join(tmp, "secret-names.json"), filepath.Join(tmp, "frame.png"), filepath.Join(tmp, "shots.jsonl"), filepath.Join(tmp, "report.json"))
	if err := os.WriteFile(filepath.Join(bin, "proofstack-uirec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := filepath.Join(tmp, "tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{".proofstack-format": "uirec\n", "vars.env": "code=GIFT-0000-1111\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const uiShots = `{"scenario":"SC-1","step":"SC-1.1","status":"passed","file":"sc-1-sc-1-1.png","caption":"SC-1 · Open the form"}
{"scenario":"SC-1","step":"SC-1.2","status":"passed","file":"sc-1-sc-1-2.png","caption":"SC-1 · Type the code GIFT-0000-1111","masked":1}
{"scenario":"SC-1","step":"SC-1.3","status":"failed","file":"sc-1-sc-1-3.png","caption":"SC-1 · Send · failed: expected \"Hi\", got \"Bye\""}
{"scenario":"SC-2","step":"SC-2.1","status":"passed","file":"sc-2-sc-2-1.png","caption":"SC-2 · Open the form"}
`

// HONEY-179 R2: a browser back end's screenshots become one clip per
// scenario, in step order, listed in the run and shown in their scenario.
func TestRunRecordUI(t *testing.T) {
	t.Run("png", func(t *testing.T) {
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, uiShots)
		code, out, errOut := call("--json", "run", "--record", "png", dir)
		if code != 1 {
			t.Fatalf("run --record png exited %d, want 1 (a step failed):\n%s\n%s", code, out, errOut)
		}
		doc := oneJSON(t, out)
		if doc["recording_error"] != nil {
			t.Fatalf("recording failed: %v", doc["recording_error"])
		}
		recs := doc["recordings"].([]any)
		if len(recs) != 2 {
			t.Fatalf("recordings: %v, want one per scenario", recs)
		}
		first := recs[0].(map[string]any)
		// 1500 for the first screen (the plan marks SC-1.3 critical, so the
		// first isn't key), 900 for the step in passing, 4000 for the failed one.
		if first["kind"] != "ui" || first["scenario"] != "SC-1" || first["path"] != ".proofstack/recordings/01-sc-1" || first["frames"] != 3.0 || first["duration_ms"] != 6400.0 {
			t.Errorf("first clip: %v", first)
		}
		if second := recs[1].(map[string]any); second["scenario"] != "SC-2" || second["path"] != ".proofstack/recordings/02-sc-2" {
			t.Errorf("second clip: %v", second)
		}
		names, _ := os.ReadFile(filepath.Join(tmp, "secret-names.json"))
		if string(names) != `["code"]` {
			t.Errorf("the back end was told the secrets are %s, want [\"code\"]", names)
		}
		list, err := os.ReadFile(filepath.Join(dir, ".proofstack", "recordings", "shots.jsonl"))
		if err != nil || strings.Count(string(list), "\n") != 4 {
			t.Errorf("the list of screenshots is not kept: %v\n%s", err, list)
		}
		if strings.Contains(string(list), "GIFT-0000-1111") || !strings.Contains(string(list), "Type the code "+run.Masked) {
			t.Errorf("a caption holding the secret is kept as written:\n%s", list)
		}
		if os.Getenv("PROOFSTACK_RECORD_DIR") != "" {
			t.Errorf("PROOFSTACK_RECORD_DIR is left set after the run")
		}
		page, _ := os.ReadFile(filepath.Join(dir, ".proofstack", "evidence.html"))
		sc1 := strings.Index(string(page), `id="scenario-SC-1"`)
		clip := strings.Index(string(page), "Recording saved as <span class=\"mono\">.proofstack/recordings/01-sc-1")
		if sc1 < 0 || clip < sc1 || strings.Contains(string(page), "Recorded walkthrough</h2>") {
			t.Errorf("the clip should show in its scenario's section, and no page walkthrough")
		}
		if _, err := os.Stat(filepath.Join(tmp, "storyboard.json")); err == nil {
			t.Errorf("the evidence page was filmed, though the tests took screenshots")
		}
	})

	t.Run("gif", func(t *testing.T) {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Skip("needs ffmpeg")
		}
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, uiShots)
		code, out, _ := call("--json", "run", "--record", "gif", dir)
		if code != 1 {
			t.Fatalf("exit %d, want 1:\n%s", code, out)
		}
		for _, name := range []string{"01-sc-1.gif", "02-sc-2.gif"} {
			b, err := os.ReadFile(filepath.Join(dir, ".proofstack", "recordings", name))
			if err != nil || !strings.HasPrefix(string(b), "GIF89a") {
				t.Errorf("%s is not a GIF: %v", name, err)
			}
		}
		page, _ := os.ReadFile(filepath.Join(dir, ".proofstack", "evidence.html"))
		if strings.Count(string(page), `class="walk clip"`) != 2 || strings.Count(string(page), `src="data:image/gif;base64,`) != 2 {
			t.Errorf("each scenario should show its GIF")
		}
	})

	t.Run("bad shot", func(t *testing.T) {
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, `{"scenario":"SC-1","step":"SC-1.1","status":"passed","file":"../../etc/passwd"}`+"\n")
		code, out, _ := call("--json", "run", "--record", "png", dir)
		doc := oneJSON(t, out)
		if code != 1 || !strings.Contains(fmt.Sprint(doc["recording_error"]), "PNG files in the record folder") {
			t.Errorf("a shot outside the folder: exit %d\n%s", code, out)
		}
	})

	t.Run("no secrets", func(t *testing.T) {
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, uiShots)
		ir, _ := os.ReadFile(filepath.Join(tmp, "ir.json"))
		ir = []byte(strings.Replace(string(ir), `,{"name":"code","secret":true}`, "", 1))
		if err := os.WriteFile(filepath.Join(tmp, "ir.json"), ir, 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out, _ := call("--json", "run", "--record", "png", dir); code != 1 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if names, _ := os.ReadFile(filepath.Join(tmp, "secret-names.json")); string(names) != "[]" {
			t.Errorf("with no secrets the back end was told %s, want []", names)
		}
	})

	t.Run("not recording", func(t *testing.T) {
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, uiShots)
		// A value left in the shell must not turn recording on.
		t.Setenv("PROOFSTACK_RECORD_DIR", tmp)
		if code, out, _ := call("--json", "run", dir); code != 1 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if _, err := os.Stat(filepath.Join(tmp, "secret-names.json")); err == nil {
			t.Error("the back end was asked to take screenshots without --record")
		}
	})

	t.Run("no shots", func(t *testing.T) {
		tmp := t.TempDir()
		dir := fakeUIPlugin(t, tmp, "")
		code, out, _ := call("--json", "run", "--record", "png", dir)
		recs, _ := oneJSON(t, out)["recordings"].([]any)
		if code != 1 || len(recs) != 1 {
			t.Fatalf("exit %d, recordings %v\n%s", code, recs, out)
		}
		rec := recs[0].(map[string]any)
		if rec["kind"] != "evidence" || !strings.Contains(fmt.Sprint(rec["note"]), "took no screenshots") {
			t.Errorf("tests without screenshots should film the evidence page and say why: %v", rec)
		}
	})
}

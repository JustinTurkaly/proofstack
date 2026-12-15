package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// stubSession makes the doctor read a fake machine and the start do what
// start says, and puts both back after the test.
func stubSession(t *testing.T, env map[string]string, start func() error) *int {
	t.Helper()
	calls := 0
	oldM, oldS := sessionMachine, sessionStartFn
	sessionMachine = func() machine {
		return fakeMachine(map[string]bool{"go": true, "docker": true, "dockerd-up": true, "git": true}, env, nil)
	}
	sessionStartFn = func(*app, *stackfile.File, string, time.Duration, *stackfile.Environment, bool, string) error {
		calls++
		return start()
	}
	t.Cleanup(func() { sessionMachine, sessionStartFn = oldM, oldS })
	return &calls
}

func sessionJSON(t *testing.T, args ...string) map[string]any {
	t.Helper()
	code, out, errOut := run(append([]string{"hook", "session-start", "--json"}, args...)...)
	if code != 0 {
		t.Fatalf("session-start must exit 0, got %d: %s %s", code, out, errOut)
	}
	return oneJSON(t, out)
}

func TestSessionStartOff(t *testing.T) {
	t.Setenv(sessionStartEnv, "off")
	calls := stubSession(t, nil, func() error { return nil })
	doc := sessionJSON(t, "--file", writeDoctorStack(t, doctorStack))
	if doc["state"] != sessionSkipped || *calls != 0 {
		t.Errorf("state %v, starts %d", doc["state"], *calls)
	}
}

func TestSessionStartNoStack(t *testing.T) {
	t.Setenv(sessionStartEnv, "")
	doc := sessionJSON(t, "--file", filepath.Join(t.TempDir(), "envstack.yaml"))
	if doc["state"] != sessionNoStack {
		t.Errorf("state %v", doc["state"])
	}
	_, out, _ := run("hook", "session-start", "--file", filepath.Join(t.TempDir(), "envstack.yaml"))
	if !strings.Contains(out, "envstack init") {
		t.Errorf("the text should point at envstack init: %s", out)
	}
}

func TestSessionStartMissingSecretDoesntStart(t *testing.T) {
	t.Setenv(sessionStartEnv, "")
	calls := stubSession(t, map[string]string{}, func() error { return nil })
	file := writeDoctorStack(t, doctorStack)
	doc := sessionJSON(t, "--file", file)
	if doc["state"] != sessionNotStarted || *calls != 0 {
		t.Fatalf("state %v, starts %d", doc["state"], *calls)
	}
	if p := doc["problems"].([]any); len(p) != 1 || !strings.Contains(p[0].(string), "DB_PASSWORD") {
		t.Errorf("problems = %v", p)
	}
	_, out, _ := run("hook", "session-start", "--file", file)
	if !strings.Contains(out, "isn't running") || !strings.Contains(out, "DB_PASSWORD") {
		t.Errorf("text: %s", out)
	}
}

func TestSessionStartDoctorOnly(t *testing.T) {
	t.Setenv(sessionStartEnv, "doctor")
	calls := stubSession(t, map[string]string{"DB_PASSWORD": "dev"}, func() error { return nil })
	doc := sessionJSON(t, "--file", writeDoctorStack(t, doctorStack))
	if doc["state"] != sessionChecked || *calls != 0 || doc["doctor"] == nil {
		t.Errorf("state %v, starts %d, doctor %v", doc["state"], *calls, doc["doctor"])
	}
}

func TestSessionStartStartsAndReportsFailure(t *testing.T) {
	t.Setenv(sessionStartEnv, "")
	calls := stubSession(t, map[string]string{"DB_PASSWORD": "dev"}, func() error {
		return &cliError{Code: exitToolMissing, Message: "no Docker daemon answers", Fix: "start Docker"}
	})
	file := writeDoctorStack(t, doctorStack)
	doc := sessionJSON(t, "--file", file, "--instance", "s1")
	if doc["state"] != sessionNotStarted || *calls != 1 {
		t.Fatalf("state %v, starts %d", doc["state"], *calls)
	}
	if why := doc["why"].(string); !strings.Contains(why, "no Docker daemon answers") || !strings.Contains(why, "start Docker") {
		t.Errorf("why = %q", why)
	}

	sessionStartFn = func(*app, *stackfile.File, string, time.Duration, *stackfile.Environment, bool, string) error {
		return nil
	}
	doc = sessionJSON(t, "--file", file, "--instance", "s1")
	if doc["state"] != sessionStarted || doc["instance"] != "s1" || !strings.HasSuffix(doc["vars_file"].(string), "vars.env") {
		t.Errorf("after a good start: %v", doc)
	}
}

func TestSessionStartBadFlag(t *testing.T) {
	if code, _, _ := run("hook", "session-start", "--driver", "boat"); code != exitBadInput {
		t.Errorf("a bad --driver exits %d, want 2", code)
	}
	if code, _, _ := run("hook", "nope"); code != exitBadInput {
		t.Errorf("an unknown hook command exits %d, want 2", code)
	}
}

func TestHookInstallKeepsSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	before := `{"permissions":{"allow":["Bash(ls)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"true"}]}]}}`
	os.WriteFile(path, []byte(before), 0o644)

	code, out, _ := run("hook", "install", "--json", "--dir", dir)
	if code != 0 || oneJSON(t, out)["added"] != true {
		t.Fatalf("exit %d: %s", code, out)
	}
	var got struct {
		Permissions map[string]any `json:"permissions"`
		Hooks       map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Permissions == nil || len(got.Hooks["PreToolUse"]) != 1 {
		t.Errorf("install dropped settings: %s", raw)
	}
	ss := got.Hooks["SessionStart"]
	if len(ss) != 1 || ss[0].Hooks[0].Command != hookCommand || ss[0].Hooks[0].Timeout != hookTimeout {
		t.Errorf("SessionStart = %+v", ss)
	}

	code, out, _ = run("hook", "install", "--json", "--dir", dir)
	again, _ := os.ReadFile(path)
	if code != 0 || oneJSON(t, out)["added"] != false || !bytes.Equal(raw, again) {
		t.Errorf("a second install changed the file or added again: %s", out)
	}
}

func TestHookInstallRefusesBadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("{nope"), 0o644)
	if code, _, _ := run("hook", "install", "--dir", dir); code != exitBadInput {
		t.Errorf("exit %d, want 2", code)
	}
	if b, _ := os.ReadFile(path); string(b) != "{nope" {
		t.Error("install changed a file it couldn't read")
	}
}

func TestHookInstallDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	code, out, _ := run("hook", "install", "--dry-run", "--json", "--dir", dir)
	if code != 0 || oneJSON(t, out)["added"] != true {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a dry run wrote .claude")
	}
}

func TestPluginSessionStartHook(t *testing.T) {
	root := filepath.Join("..", "..", "agents", "claude-code", "hooks")
	var hooks struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &hooks); err != nil {
		t.Fatalf("hooks.json: %v", err)
	}
	ss := hooks.Hooks["SessionStart"]
	if len(ss) != 1 || len(ss[0].Hooks) != 1 {
		t.Fatalf("want one SessionStart hook, got %+v", ss)
	}
	h := ss[0].Hooks[0]
	if h.Type != "command" || !strings.Contains(h.Command, "${CLAUDE_PLUGIN_ROOT}/hooks/session-start.sh") || h.Timeout < 60 {
		t.Errorf("hook = %+v", h)
	}
	script := filepath.Join(root, "session-start.sh")
	info, err := os.Stat(script)
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("session-start.sh missing or not executable: %v", err)
	}
	b, _ := os.ReadFile(script)
	for _, want := range []string{hookMarker, sessionStartEnv, "exit 0"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("session-start.sh doesn't mention %q", want)
		}
	}
}

func TestSessionStartGivesUpInTime(t *testing.T) {
	t.Setenv(sessionStartEnv, "")
	release, finished := make(chan struct{}), make(chan struct{})
	stubSession(t, map[string]string{"DB_PASSWORD": "dev"}, func() error { <-release; close(finished); return nil })
	defer func() { close(release); <-finished }()
	old := sessionGrace
	sessionGrace = 50 * time.Millisecond
	t.Cleanup(func() { sessionGrace = old })
	doc := sessionJSON(t, "--file", writeDoctorStack(t, doctorStack), "--wait", "50ms")
	if doc["state"] != sessionNotStarted || !strings.Contains(doc["why"].(string), "still starting") {
		t.Errorf("a start that runs long: %v", doc)
	}
	if code, _, _ := run("hook", "session-start", "--wait", "10m"); code != exitBadInput {
		t.Errorf("--wait over the cap exits %d, want 2", code)
	}
}

func TestHookInstallEdgeCases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(path), 0o755)

	os.WriteFile(path, []byte(`{"hooks":{"SessionStart":"nope"}}`), 0o644)
	if code, _, _ := run("hook", "install", "--dir", dir); code != exitBadInput {
		t.Errorf("a SessionStart that isn't a list: exit %d, want 2", code)
	}

	// The marker in a permission isn't the hook.
	os.WriteFile(path, []byte(`{"permissions":{"allow":["Bash(envstack hook session-start)"]}}`), 0o644)
	code, out, _ := run("hook", "install", "--json", "--dir", dir)
	if code != 0 || oneJSON(t, out)["added"] != true {
		t.Errorf("a permission naming the command counted as the hook: %s", out)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "&& if command -v envstack") || strings.Contains(string(raw), `\u0026`) {
		t.Errorf("the command should be written plainly: %s", raw)
	}

	// A hook in the personal settings counts too.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, ".claude"), 0o755)
	local := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"envstack hook session-start"}]}]}}`
	os.WriteFile(filepath.Join(other, ".claude", "settings.local.json"), []byte(local), 0o644)
	code, out, _ = run("hook", "install", "--json", "--dir", other)
	if code != 0 || oneJSON(t, out)["added"] != false {
		t.Errorf("a hook in settings.local.json wasn't seen: %s", out)
	}
	if _, err := os.Stat(filepath.Join(other, ".claude", "settings.json")); err == nil {
		t.Error("install wrote settings.json though the hook was in settings.local.json")
	}
}

func TestInitStopsOnBadSettingsBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(shopRepo)); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
	os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte("{nope"), 0o644)
	if code, _, _ := run("init", "--dir", dir); code != exitBadInput {
		t.Errorf("exit %d, want 2", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "envstack.yaml")); err == nil {
		t.Error("init wrote envstack.yaml before finding the settings file was bad")
	}
	if code, out, _ := run("init", "--hook=false", "--json", "--dir", dir); code != 0 || oneJSON(t, out)["hook"] != nil {
		t.Errorf("--hook=false: exit %d, %s", code, out)
	}
}

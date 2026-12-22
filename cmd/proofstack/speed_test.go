//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func speedFolder(t *testing.T, speed string) string {
	t.Helper()
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	tmp := t.TempDir()
	js := filepath.Join(tmp, "plan.json")
	plan := fmt.Sprintf(`{"schema":"proofstack.plan/v1","title":"Speed","scenarios":[{"id":"SC-1","title":"Speed","steps":[
 {"id":"SC-1.1","kind":"speed","name":"Fast","speed":%s,"expect":[{"subject":"max","op":"at_most","value":60000}]}]}]}`, speed)
	if err := os.WriteFile(js, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "curl")
	if code, out, errOut := call("emit", "--to", "curl", "-o", dir, js); code != 0 {
		t.Fatalf("emit exited %d:\n%s%s", code, out, errOut)
	}
	return dir
}

// A stop mid-run ends the program a speed step started, too.
func TestStoppedRunStopsWhatItMeasures(t *testing.T) {
	alive := filepath.Join(t.TempDir(), "alive")
	dir := speedFolder(t, `{"command":{"command":"sh","args":["-c","while true; do echo >> `+alive+`; sleep 0.02; done"]},"samples":1,"rounds":1,"timeout_ms":20000}`)
	go func() {
		for range 1000 {
			if fi, err := os.Stat(alive); err == nil && fi.Size() > 0 {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	code, _, errOut := call("run", dir)
	if code != 2 || !strings.Contains(errOut, "stopped before it finished") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	a, _ := os.ReadFile(alive)
	time.Sleep(100 * time.Millisecond)
	if b, _ := os.ReadFile(alive); len(a) == 0 || string(a) != string(b) {
		t.Error("the measured program is still running")
	}
}

func TestSpeedStepSecretsInTheTest(t *testing.T) {
	for name, tc := range map[string]struct{ speed, level string }{
		"header": {`{"request":{"method":"GET","url":"http://x","headers":[{"name":"Authorization","value":"Bearer hush-hush-9"}]}}`, "error"},
		"url":    {`{"request":{"method":"GET","url":"http://x?api_key=hush-hush-9"}}`, "warning"},
		"env":    {`{"command":{"command":"true","env":[{"name":"API_KEY","value":"hush-hush-9"}]}}`, "warning"},
		"body":   {`{"request":{"method":"POST","url":"http://x","body":{"json":{"password":"hush-hush-9"}}}}`, "warning"},
	} {
		dir := speedFolder(t, tc.speed)
		_, fs := lintFindings(t, dir)
		if got := checks(fs); strings.Count(got, "credential-in-test") != 1 || !strings.Contains(got, tc.level+" credential-in-test SC-1.1") {
			t.Errorf("%s: lint says\n%s", name, got)
		}
		page := filepath.Join(t.TempDir(), "plan.html")
		if code, out, errOut := call("plan", "-o", page, dir); code != 0 {
			t.Fatalf("%s: plan exited %d:\n%s%s", name, code, out, errOut)
		}
		if b, err := os.ReadFile(page); err != nil || strings.Contains(string(b), "hush-hush-9") {
			t.Errorf("%s: the plan page shows the secret (%v)", name, err)
		}
	}
	dir := speedFolder(t, `{"request":{"method":"GET","url":"http://x?api_key={{k}}","headers":[{"name":"Authorization","value":"Bearer {{k}}"}]}}`)
	if _, fs := lintFindings(t, dir); strings.Contains(checks(fs), "credential-in-test") {
		t.Errorf("a variable is not a secret in the test:\n%s", checks(fs))
	}
}

//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/instance"
)

// stack writes a stack file with no dependencies and, when up is true, an
// instance state with one host service (this test's own process, which
// is running) and its vars file.
func stack(t *testing.T, up bool, pid int) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "envstack.yaml")
	if err := os.WriteFile(file, []byte("version: 1\nname: demo\noutputs:\n  base_url: http://127.0.0.1:1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !up {
		return file
	}
	inst := instance.New(dir, "main")
	if err := inst.Prepare(); err != nil {
		t.Fatal(err)
	}
	st := &instance.State{Stack: "demo", Instance: "main", Started: time.Now(),
		Services: []*instance.ServiceState{{Name: "api", Pid: pid, Log: "api.log"}}}
	if err := inst.SaveState(st); err != nil {
		t.Fatal(err)
	}
	if err := inst.WriteFile("vars.env", []byte("# test\nbase_url=http://127.0.0.1:1\nmy-key=a'b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// service starts a stand-in host service: a process group leader, as
// envstack up starts them, stopped when the test ends.
func service(t *testing.T) int {
	t.Helper()
	c := exec.Command("sleep", "60")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	return c.Process.Pid
}

func TestEnvFormats(t *testing.T) {
	file := stack(t, true, os.Getpid())
	code, out, _ := run("env", "--file", file)
	if code != 0 || out != "base_url=http://127.0.0.1:1\nmy-key=a'b\n" {
		t.Fatalf("dotenv: %d %q", code, out)
	}
	_, out, _ = run("env", "--file", file, "--format", "shell")
	if !strings.Contains(out, `export my_key='a'\''b'`) {
		t.Fatalf("shell: %q", out)
	}
	_, out, _ = run("env", "--file", file, "--format", "json")
	if m := oneJSON(t, out); m["base_url"] != "http://127.0.0.1:1" {
		t.Fatalf("json: %q", out)
	}
	_, out, _ = run("--json", "env", "--file", file)
	if m := oneJSON(t, out); m["instance"] != "main" {
		t.Fatalf("--json: %q", out)
	}
	if code, _, _ := run("--json", "env", "--file", file, "--format", "shell"); code != exitBadInput {
		t.Fatalf("--json with --format shell should be bad input, got %d", code)
	}
}

func TestExecNotUp(t *testing.T) {
	code, _, errOut := run("exec", "--file", stack(t, false, 0), "--", "true")
	if code != exitUnhealthy || !strings.Contains(errOut, "envstack up") {
		t.Fatalf("want exit 1 pointing to up, got %d %q", code, errOut)
	}
}

func TestExecStoppedService(t *testing.T) {
	// A pid far above any this machine hands out stands for a service
	// that stopped.
	code, _, errOut := run("exec", "--file", stack(t, true, 1<<30), "--", "true")
	if code != exitUnhealthy || !strings.Contains(errOut, "api is stopped") || !strings.Contains(errOut, "envstack up") {
		t.Fatalf("want exit 1 naming the stopped service, got %d %q", code, errOut)
	}
}

func TestExecRunsWithVars(t *testing.T) {
	file := stack(t, true, service(t))
	// env, not a shell: shells drop names with a -, Proofstack doesn't.
	code, out, errOut := run("exec", "--file", file, "--", "env")
	if code != 0 || !strings.Contains(out, "\nPROOFSTACK_VAR_base_url=http://127.0.0.1:1\n") ||
		!strings.Contains(out, "\nPROOFSTACK_VAR_my-key=a'b\n") || !strings.Contains(out, "\nENVSTACK_INSTANCE=main\n") {
		t.Fatalf("want the outputs in env, got %d %q %q", code, out, errOut)
	}
	if code, _, _ := run("exec", "--file", file, "--", "sh", "-c", "exit 5"); code != 5 {
		t.Fatalf("want the command's exit code 5, got %d", code)
	}
}

func TestExecSignalCode(t *testing.T) {
	code, _, _ := run("exec", "--file", stack(t, true, service(t)), "--", "sh", "-c", "kill -TERM $$")
	if code != 128+int(syscall.SIGTERM) {
		t.Fatalf("want %d for a command ended by SIGTERM, got %d", 128+int(syscall.SIGTERM), code)
	}
}

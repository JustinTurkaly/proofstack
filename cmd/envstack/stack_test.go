//go:build unix

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	schema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

// These stacks have no Compose dependencies, so they run without Docker.

func writeStack(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "envstack.yaml")
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func validReport(t *testing.T, out string) map[string]any {
	t.Helper()
	errs, err := schema.ValidateAs(schema.Report, []byte(out))
	if err != nil || len(errs) > 0 {
		t.Fatalf("report doesn't match the schema: %v %v\n%s", err, errs, out)
	}
	return oneJSON(t, out)
}

func TestUpHealthyStatusLogsDown(t *testing.T) {
	f := writeStack(t, `version: 1
name: tiny
services:
  worker:
    command: [sh, -c, "echo worker started with $GREETING; sleep 60"]
    env: { GREETING: hi }
    ready: { command: "true", timeout: 5s }
outputs:
  note: "worker on ${host}"
`)
	dir := filepath.Dir(f)
	defer run("down", "--file", f)

	code, out, errOut := run("up", "--json", "--file", f)
	if code != exitOK {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	r := validReport(t, out)
	svcs := r["services"].([]any)
	if r["healthy"] != true || len(svcs) != 1 || svcs[0].(map[string]any)["state"] != "healthy" {
		t.Fatalf("got %v", r)
	}
	for _, p := range []string{".envstack/.gitignore", ".envstack/main/report.json", ".envstack/main/vars.env", ".envstack/main/state.json"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	if fi, _ := os.Stat(filepath.Join(dir, ".envstack/main/vars.env")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("vars.env mode %v", fi.Mode().Perm())
	}

	code, out, _ = run("status", "--json", "--file", f)
	s := oneJSON(t, out)
	if code != exitOK || s["running"] != true {
		t.Fatalf("status %d %v", code, s)
	}

	code, out, _ = run("logs", "worker", "--json", "--file", f)
	if code != exitOK || !strings.Contains(out, "worker started with hi") {
		t.Fatalf("logs %d %s", code, out)
	}
	if code, _, _ = run("logs", "nope", "--file", f); code != exitBadInput {
		t.Fatalf("unknown name gave %d", code)
	}

	code, out, _ = run("down", "--json", "--file", f)
	d := oneJSON(t, out)
	if code != exitOK || d["compose"] != "skipped" || len(d["stopped_services"].([]any)) != 1 {
		t.Fatalf("down %d %v", code, d)
	}
	if _, err := os.Stat(filepath.Join(dir, ".envstack/main/state.json")); !os.IsNotExist(err) {
		t.Fatal("down should clear the state")
	}
	code, out, _ = run("status", "--json", "--file", f)
	if s := oneJSON(t, out); code != exitOK || s["running"] != false {
		t.Fatalf("status after down %d %v", code, s)
	}
}

func TestUpServiceCrashes(t *testing.T) {
	f := writeStack(t, `version: 1
name: crash
services:
  broken:
    command: [sh, -c, "echo starting; echo cannot read config/local.yaml >&2; exit 3"]
    ready: { http: /healthz, timeout: 10s }
  web:
    command: [sh, -c, "sleep 60"]
    needs: [broken]
`)
	defer run("down", "--file", f)
	code, out, _ := run("up", "--json", "--file", f)
	if code != exitUnhealthy {
		t.Fatalf("code %d\n%s", code, out)
	}
	r := validReport(t, out)
	svcs := r["services"].([]any)
	broken, web := svcs[0].(map[string]any), svcs[1].(map[string]any)
	tail := strings.Join(toStrings(broken["log_tail"]), "\n")
	if r["healthy"] != false || broken["state"] != "failed" || broken["exit_code"] != float64(3) ||
		!strings.Contains(tail, "cannot read config/local.yaml") || broken["fix"] == "" {
		t.Fatalf("broken: %v", broken)
	}
	if web["state"] != "not_started" || web["blocked_by"] != "broken" {
		t.Fatalf("web: %v", web)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(f), ".envstack/main/vars.env")); !os.IsNotExist(err) {
		t.Fatal("vars.env is only written for a healthy stack")
	}
}

func TestDownWhenNothingIsUp(t *testing.T) {
	f := writeStack(t, "version: 1\nname: idle\nservices:\n  a:\n    command: [sleep, \"1\"]\n")
	code, out, _ := run("down", "--file", f)
	if code != exitOK || !strings.Contains(out, "isn't up") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(f), ".envstack")); !os.IsNotExist(err) {
		t.Fatal("down on a stack that isn't up should leave no folder")
	}
}

// down without saved state leaves a Compose project of the same name alone.
func TestDownWithoutStateLeavesCompose(t *testing.T) {
	f := writeStack(t, "version: 1\nname: mine\ncompose: compose.yaml\ndependencies:\n  db: {}\nservices:\n  a:\n    command: [sleep, \"1\"]\n")
	if err := os.WriteFile(filepath.Join(filepath.Dir(f), "compose.yaml"), []byte("services:\n  db:\n    image: postgres:16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run("down", "--json", "--file", f)
	d := oneJSON(t, out)
	if code != exitOK || d["compose"] != "skipped" || d["project"] != "mine-main" {
		t.Fatalf("%d %v", code, d)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(f), ".envstack")); !os.IsNotExist(err) {
		t.Fatal("down without state should leave no folder")
	}
}

// A port someone else holds stops the service before it starts, rather
// than letting the other process answer its ready check.
func TestUpPortTaken(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	f := writeStack(t, fmt.Sprintf("version: 1\nname: taken\nservices:\n  api:\n    port: %d\n    command: [sh, -c, \"sleep 60\"]\n    ready: { http: /healthz, timeout: 5s }\n", port))
	defer run("down", "--file", f)
	code, out, _ := run("up", "--json", "--file", f)
	r := validReport(t, out)
	api := r["services"].([]any)[0].(map[string]any)
	if code != exitUnhealthy || api["state"] != "failed" || !strings.Contains(api["fix"].(string), fmt.Sprint(port)) {
		t.Fatalf("%d %v", code, api)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

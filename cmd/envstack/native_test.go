//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const nativeCompose = `services:
  box:
    image: alpine:3.20
    ports: ["9000"]
  init:
    image: alpine:3.20
    restart: "no"
`

func writeNativeStack(t *testing.T, body string) string {
	t.Helper()
	f := writeStack(t, body)
	if err := os.WriteFile(filepath.Join(filepath.Dir(f), "compose.yaml"), []byte(nativeCompose), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestNativeUpStatusDown(t *testing.T) {
	f := writeNativeStack(t, `version: 1
name: native-tiny
compose: compose.yaml
dependencies:
  box:
    native:
      run: [sh, -c, "echo box on ${port.9000}; echo kept > ${data}/note; sleep 60"]
      ready: { command: "true", timeout: 5s }
  init:
    wait: completed
    native:
      run: [sh, -c, "echo init done for ${box.port}"]
services:
  app:
    command: [sh, -c, "sleep 60"]
    needs: [box, init]
    ready: { command: "true", timeout: 5s }
`)
	dir := filepath.Dir(f)
	defer run("down", "--file", f)

	code, out, errOut := run("up", "--json", "--driver", "native", "--file", f)
	if code != exitOK {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	r := validReport(t, out)
	drv, _ := r["driver"].(map[string]any)
	if r["healthy"] != true || drv["name"] != "native" {
		t.Fatalf("got %v", r)
	}
	states := map[string]any{}
	for _, d := range r["dependencies"].([]any) {
		m := d.(map[string]any)
		states[m["name"].(string)] = m["state"]
	}
	if states["box"] != "healthy" || states["init"] != "completed" {
		t.Fatalf("dependencies %v", states)
	}
	if _, err := os.Stat(filepath.Join(dir, ".envstack/main/data/box/note")); err != nil {
		t.Fatal(err)
	}

	code, out, _ = run("logs", "box", "--json", "--file", f)
	if code != exitOK || !strings.Contains(out, "box on ") {
		t.Fatalf("logs %d %s", code, out)
	}

	code, out, _ = run("down", "--json", "--file", f)
	d := oneJSON(t, out)
	if code != exitOK || len(toStrings(d["stopped_dependencies"])) != 1 {
		t.Fatalf("down %d %v", code, d)
	}
	if _, err := os.Stat(filepath.Join(dir, ".envstack/main/data")); !os.IsNotExist(err) {
		t.Fatal("down should remove the native data folder")
	}
}

func TestNativeDependencyCrashes(t *testing.T) {
	f := writeNativeStack(t, `version: 1
name: native-crash
compose: compose.yaml
dependencies:
  box:
    native:
      run: [sh, -c, "echo disk full >&2; exit 4"]
      ready: { command: "false", timeout: 5s }
services:
  app:
    command: [sh, -c, "sleep 60"]
    needs: [box]
`)
	defer run("down", "--file", f)
	code, out, _ := run("up", "--json", "--driver", "native", "--file", f)
	if code != exitUnhealthy {
		t.Fatalf("code %d\n%s", code, out)
	}
	r := validReport(t, out)
	box := r["dependencies"].([]any)[0].(map[string]any)
	if box["state"] != "failed" || box["exit_code"] != float64(4) ||
		!strings.Contains(strings.Join(toStrings(box["log_tail"]), "\n"), "disk full") {
		t.Fatalf("box: %v", box)
	}
}

func TestNativeNeedsABlockForEveryDependency(t *testing.T) {
	f := writeNativeStack(t, `version: 1
name: native-partial
compose: compose.yaml
dependencies:
  box:
    native:
      run: [sh, -c, "sleep 60"]
  init:
    wait: completed
`)
	code, _, errOut := run("up", "--driver", "native", "--file", f)
	if code != exitBadInput || !strings.Contains(errOut, "init") {
		t.Fatalf("code %d\n%s", code, errOut)
	}
}

func TestNativeKeptProcessSurvivesAFailedUp(t *testing.T) {
	body := `version: 1
name: native-keep
compose: compose.yaml
dependencies:
  box:
    native:
      run: [sh, -c, "echo box; sleep 60"]
      ready: { command: "true", timeout: 5s }
      setup:
        - "echo once >> ${data}/setup-runs"
`
	f := writeNativeStack(t, body)
	dir := filepath.Dir(f)
	defer run("down", "--file", f)
	if code, out, errOut := run("up", "--driver", "native", "--file", f); code != exitOK {
		t.Fatalf("first up %d\n%s\n%s", code, out, errOut)
	}
	// The same block again keeps the process and doesn't repeat setup.
	if code, out, errOut := run("up", "--driver", "native", "--file", f); code != exitOK {
		t.Fatalf("second up %d\n%s\n%s", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".envstack/main/data/box/setup-runs"))
	if strings.Count(string(b), "once") != 1 {
		t.Fatalf("setup ran %d times", strings.Count(string(b), "once"))
	}
	// A stack file that no longer resolves fails the up, but down still
	// stops the process from the earlier one.
	broken := strings.Replace(body, `"echo box; sleep 60"`, `"echo ${env.NATIVE_KEEP_UNSET}; sleep 60"`, 1)
	if err := os.WriteFile(f, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run("up", "--driver", "native", "--file", f); code == exitOK {
		t.Fatal("up with an unset env reference should fail")
	}
	code, out, _ := run("down", "--json", "--file", f)
	if d := oneJSON(t, out); code != exitOK || len(toStrings(d["stopped_dependencies"])) != 1 {
		t.Fatalf("down %d %v", code, d)
	}
}

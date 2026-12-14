package stackfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPass(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("config/a.yaml", "http:\n  addr: x\n")
	write("envstack.yaml", `version: 1
name: pass
services:
  byarg:
    go: ./cmd/app
    config:
      file: config/a.yaml
      pass: { arg: --config }
      set: { http.addr: "127.0.0.1:${port}" }
  bydir:
    go: ./cmd/app
    needs: [db]
    ready: { command: [./scripts/ready.sh] }
    config:
      file: config/a.yaml
      pass: { workdir: true, env: CONFIG_FILE }
      set: { http.addr: "127.0.0.1:${port}", http.extra: on }
dependencies:
  db:
    preset: postgres
    stub: { set: { db.password: hunter2 } }
profiles:
  p:
    under_test: [bydir, byarg]
    modes: { db: stub }
`)
	f, err := Load(filepath.Join(dir, "envstack.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	n := 9000
	e, err := f.Profile("p")
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Plan(PlanOptions{Instance: "t", FreePort: func() (int, error) { n++; return n, nil }, Env: e})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*PlannedService{}
	for _, s := range p.Services {
		by[s.Name] = s
	}
	a := by["byarg"]
	if got := strings.Join(a.Command, " "); got != ".envstack/t/bin/byarg --config .envstack/t/config/byarg/a.yaml" {
		t.Errorf("byarg command = %q", got)
	}
	d := by["bydir"]
	if d.Dir != ".envstack/t/run/bydir" || d.Command[0] != "../../bin/bydir" || d.Config.Out != ".envstack/t/run/bydir/config/a.yaml" {
		t.Errorf("bydir runs %q from %q writing %q", d.Command[0], d.Dir, d.Config.Out)
	}
	if d.Env["CONFIG_FILE"] != "config/a.yaml" || d.ReadyDir != "." {
		t.Errorf("bydir gets CONFIG_FILE %q and is checked from %q", d.Env["CONFIG_FILE"], d.ReadyDir)
	}
	if got := d.Config.Set["db.password"]; got != "••••" {
		t.Errorf("the stub's password shows as %v", got)
	}
	var warned bool
	for _, w := range p.Warnings {
		warned = warned || strings.Contains(w.Message, "sets http.extra, which config/a.yaml doesn't have")
	}
	if !warned {
		t.Errorf("no warning for http.extra: %v", p.Warnings)
	}
}

func TestConfigRefused(t *testing.T) {
	for name, block := range map[string]string{
		"no file":   "{ pass: { env: C } }",
		"outside":   "{ file: ../a.yaml }",
		"not yaml":  "{ file: a.json }",
		"not there": "{ file: nope.yaml }",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.json"), []byte("{}"), 0o644)
		os.WriteFile(filepath.Join(dir, "envstack.yaml"), []byte("version: 1\nname: r\nservices:\n  s:\n    command: [x]\n    config: "+block+"\n"), 0o644)
		if _, err := Load(filepath.Join(dir, "envstack.yaml")); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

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
    config:
      file: config/a.yaml
      pass: { workdir: true }
      set: { http.addr: "127.0.0.1:${port}", http.extra: on }
`)
	f, err := Load(filepath.Join(dir, "envstack.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	n := 9000
	p, err := f.Plan(PlanOptions{Instance: "t", FreePort: func() (int, error) { n++; return n, nil }})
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
	var warned bool
	for _, w := range p.Warnings {
		warned = warned || strings.Contains(w.Message, "sets http.extra, which config/a.yaml doesn't have")
	}
	if !warned {
		t.Errorf("no warning for http.extra: %v", p.Warnings)
	}
}

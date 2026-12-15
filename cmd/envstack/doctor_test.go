package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeMachine(have map[string]bool, env map[string]string, busy map[int]bool) machine {
	return machine{
		lookPath: func(b string) (string, error) {
			if have[b] {
				return "/usr/bin/" + b, nil
			}
			return "", errors.New("not found")
		},
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			switch {
			case name == "go":
				return []byte("go1.25.4\n"), nil
			case name == "docker" && args[0] == "compose":
				return []byte("2.29.1\n"), nil
			case name == "docker" && have["dockerd-up"]:
				return []byte("27.3.1\n"), nil
			}
			return []byte("Cannot connect to the Docker daemon"), errors.New("exit 1")
		},
		getenv:   func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		portFree: func(p int) bool { return !busy[p] },
		goos:     "linux",
		euid:     1000,
	}
}

func byID(doc *doctorDoc) map[string]*doctorCheck {
	out := map[string]*doctorCheck{}
	for _, c := range doc.Checks {
		out[c.ID] = c
	}
	return out
}

func writeDoctorStack(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "envstack.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const doctorStack = `version: 1
name: shop
dependencies:
  db:
    preset: postgres
    ports: ["15432:5432"]
    env: { POSTGRES_PASSWORD: "${env.DB_PASSWORD}" }
    url: postgres://postgres:${env.DB_PASSWORD}@${host}:${port.5432}/postgres
services:
  api:
    go: ./cmd/api
    port: 18080
    needs: [db]
    env:
      DATABASE_URL: ${db.url}
      REGION: ${env.REGION:-local}
    ready: { http: /healthz }
`

func TestDoctorReady(t *testing.T) {
	all := map[string]bool{"go": true, "docker": true, "dockerd-up": true, "git": true, "hurl": true, "curl": true, "jq": true, "npx": true, "proofstack": true}
	doc := runDoctor(context.Background(), fakeMachine(all, map[string]string{"DB_PASSWORD": "x"}, nil), writeDoctorStack(t, doctorStack), false)
	if doc.Failed != 0 || doc.Warnings != 0 {
		t.Fatalf("want all passing, got %+v", doc)
	}
	c := byID(doc)
	if !strings.Contains(c["env"].Detail, "DB_PASSWORD") || strings.Contains(c["env"].Detail, "REGION") {
		t.Errorf("env needs only DB_PASSWORD (REGION has a default): %s", c["env"].Detail)
	}
	if c["docker"].Detail != "daemon 27.3.1, compose v2" {
		t.Errorf("docker detail: %s", c["docker"].Detail)
	}
}

func TestDoctorFindsWhatsMissing(t *testing.T) {
	have := map[string]bool{"go": true, "docker": true, "git": true}
	doc := runDoctor(context.Background(), fakeMachine(have, nil, map[int]bool{18080: true}), writeDoctorStack(t, doctorStack), false)
	c := byID(doc)
	want := map[string]string{"docker": checkFail, "env": checkFail, "hurl": checkWarn, "npx": "", "node": checkWarn, "ports": checkWarn, "go": checkPass, "stack-file": checkPass}
	for id, st := range want {
		if st == "" {
			continue
		}
		if c[id] == nil || c[id].Status != st {
			t.Errorf("%s: want %s, got %+v", id, st, c[id])
		}
		if st != checkPass && c[id].Fix == "" {
			t.Errorf("%s has no fix", id)
		}
	}
	if !strings.Contains(c["ports"].Detail, "18080 (api)") {
		t.Errorf("ports should name 18080 (api): %s", c["ports"].Detail)
	}
	if doc.Failed != 2 {
		t.Errorf("want 2 failed, got %d", doc.Failed)
	}
}

func TestDoctorWithoutStackFile(t *testing.T) {
	doc := runDoctor(context.Background(), fakeMachine(map[string]bool{"git": true}, nil, nil), filepath.Join(t.TempDir(), "envstack.yaml"), false)
	c := byID(doc)
	if c["stack-file"].Status != checkWarn || c["docker"].Status != checkWarn || c["go"].Status != checkWarn {
		t.Errorf("with no stack file a missing tool warns: %+v %+v %+v", c["stack-file"], c["docker"], c["go"])
	}
	if doc.Failed != 0 {
		t.Errorf("nothing should fail: %+v", doc)
	}
}

func TestDoctorBadStackFile(t *testing.T) {
	doc := runDoctor(context.Background(), fakeMachine(nil, nil, nil), writeDoctorStack(t, "version: 1\nname: x\ndependencies:\n  db: {}\n"), false)
	if c := byID(doc)["stack-file"]; c.Status != checkFail || c.Fix == "" {
		t.Errorf("want a failing stack file with a fix, got %+v", c)
	}
}

func TestVersionAtLeast(t *testing.T) {
	for _, tc := range []struct {
		have, want string
		ok         bool
	}{{"1.25.4", "1.25", true}, {"1.25", "1.25", true}, {"1.24.9", "1.25", false}, {"1.26rc1", "1.25", true}, {"2.0", "1.25", true}} {
		if got := versionAtLeast(tc.have, tc.want); got != tc.ok {
			t.Errorf("versionAtLeast(%s, %s) = %v", tc.have, tc.want, got)
		}
	}
}

func TestDoctorNamedFileMissing(t *testing.T) {
	doc := runDoctor(context.Background(), fakeMachine(map[string]bool{"git": true}, nil, nil), filepath.Join(t.TempDir(), "typo.yaml"), true)
	if doc.Checks[0].Status != checkFail || doc.Failed == 0 {
		t.Fatalf("a missing --file should fail, got %+v", doc.Checks[0])
	}
}

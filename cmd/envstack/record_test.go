package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/envstack/health"
)

func TestDataHash(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if h := dataHash(dir); h != "" {
		t.Errorf("no factories or datasets should give no hash, got %q", h)
	}
	write("envstack/factories/user.yaml", "name: user\n")
	write("envstack/datasets/small.yaml", "name: small\n")
	a := dataHash(dir)
	if !strings.HasPrefix(a, "sha256:") {
		t.Fatalf("hash = %q", a)
	}
	if b := dataHash(dir); b != a {
		t.Errorf("same files gave %q then %q", a, b)
	}
	write("envstack/datasets/small.yaml", "name: small\ncount: 2\n")
	if c := dataHash(dir); c == a {
		t.Error("a changed dataset kept the same hash")
	}
}

func TestIsHealth(t *testing.T) {
	if isHealth(nil) || isHealth(&health.Report{}) {
		t.Error("a nil or partial report counts as health")
	}
	if !isHealth(&health.Report{Schema: health.SchemaID}) {
		t.Error("a whole health report doesn't count")
	}
}

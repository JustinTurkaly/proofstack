package storeplugin

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// samplePath builds the sample plugin and the broken one into a folder
// and puts it on PATH.
func samplePath(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	out := filepath.Join(bin, Prefix+"jsonfile")
	b, err := exec.Command("go", "build", "-o", out, "../../examples/store-plugins/envstack-store-jsonfile").CombinedOutput()
	if err != nil {
		t.Fatalf("building the sample plugin: %v\n%s", err, b)
	}
	broken, err := filepath.Abs("../../examples/store-plugins/broken/" + Prefix + "broken")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(broken, filepath.Join(bin, Prefix+"broken")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return bin
}

func TestConformance(t *testing.T) {
	samplePath(t)
	ctx := context.Background()
	url := "jsonfile://" + t.TempDir()
	for _, c := range Conformance(ctx, "jsonfile", url, "customers") {
		if c.Status != "passed" {
			t.Errorf("%s %s: %s %s", c.ID, c.Name, c.Status, c.Message)
		}
	}
	cases := Conformance(ctx, "broken", url, "")
	if cases[0].Status != "failed" || !strings.Contains(cases[0].Message, `envstack-store-broken describe`) || !strings.Contains(cases[0].Message, `unknown field "color"`) {
		t.Errorf("broken plugin: %+v", cases[0])
	}
	for _, c := range cases[1:] {
		if c.Status != "skipped" {
			t.Errorf("%s ran after describe failed: %+v", c.ID, c)
		}
	}
	if _, err := Find(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing plugin: %v", err)
	}
}

func TestRefused(t *testing.T) {
	samplePath(t)
	ctx := context.Background()
	p, err := Find(ctx, "jsonfile")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Insert(ctx, Request{URL: "jsonfile://" + t.TempDir(), Record: map[string]any{"plan": "pro"}})
	var no *RefusedError
	if !errors.As(err, &no) || no.Field != "name" || no.Message != "a record needs a name" {
		t.Fatalf("got %v", err)
	}
}

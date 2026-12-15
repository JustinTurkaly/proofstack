package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/style"
)

func readPage(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// HONEY-245: pages take the repo's style, --style overrides it for one
// page, and publish --style restyles pages without touching the config.
func TestPageStyles(t *testing.T) {
	t.Setenv(style.EnvVar, "")
	dir := copyExample(t)
	writeRun(t, dir, "")
	tmp := t.TempDir()
	ev := filepath.Join(tmp, "evidence.html")

	if code, _, errOut := call("evidence", "-o", ev, "--plan", dir, runFile(dir)); code != 0 {
		t.Fatal(errOut)
	}
	plain := readPage(t, ev)
	if strings.Contains(plain, "proofstack-style") {
		t.Fatal("with no style set the page must be the default page, unchanged")
	}

	if code, out, _ := call("--json", "style", "use", "--dir", dir, "light"); code != 0 {
		t.Fatalf("style use: %d %s", code, out)
	}
	if code, _, errOut := call("evidence", "-o", ev, "--plan", dir, runFile(dir)); code != 0 {
		t.Fatal(errOut)
	}
	if style.Applied([]byte(readPage(t, ev))) != "light" {
		t.Fatal("the repo's style should apply with no flag")
	}

	if code, _, errOut := call("evidence", "--style", "compact", "-o", ev, "--plan", dir, runFile(dir)); code != 0 {
		t.Fatal(errOut)
	}
	if style.Applied([]byte(readPage(t, ev))) != "compact" {
		t.Fatal("--style should beat the repo's style")
	}
	cfg := readPage(t, filepath.Join(dir, style.ConfigFile))
	if !strings.Contains(cfg, `"light"`) {
		t.Fatalf("--style must not change the config: %s", cfg)
	}

	planHTML := filepath.Join(tmp, "plan.html")
	if code, _, errOut := call("plan", "--style", "default", "-o", planHTML, dir); code != 0 {
		t.Fatal(errOut)
	}
	if style.Applied([]byte(readPage(t, planHTML))) != "default" {
		t.Fatal("--style default on a styled repo gives the default page")
	}

	site := filepath.Join(tmp, "site")
	code, out, errOut := call("--json", "publish", "--style", "light", "--ticket", "DEMO-142", "--site", site, planHTML, ev)
	if code != 0 {
		t.Fatalf("publish --style: %d %s %s", code, out, errOut)
	}
	for _, f := range []string{"plan.html", "evidence.html", "index.html"} {
		if got := style.Applied([]byte(readPage(t, filepath.Join(site, "DEMO-142", f)))); got != "light" {
			t.Errorf("published %s has style %s, want light", f, got)
		}
	}
	if got := style.Applied([]byte(readPage(t, ev))); got != "compact" {
		t.Errorf("publish must not rewrite the page it was given (now %s)", got)
	}

	for _, args := range [][]string{
		{"evidence", "--style", "neon", "-o", ev, "--plan", dir, runFile(dir)},
		{"publish", "--style", "neon", "--ticket", "DEMO-142", "--site", site, planHTML},
		{"plan", "--style", "https://example.com/x.css", "-o", planHTML, dir},
		{"style", "use", "--dir", dir, "neon"},
	} {
		code, out, _ := call(append([]string{"--json"}, args...)...)
		if code != 2 || !strings.Contains(out, `"fix"`) {
			t.Errorf("%v: want exit 2 with a fix, got %d %s", args, code, out)
		}
	}
}

func TestStyleCommands(t *testing.T) {
	t.Setenv(style.EnvVar, "")
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, _ := call("--json", "style", "list", "--dir", root)
	doc := oneJSON(t, out)
	if code != 0 || doc["current"].(map[string]any)["name"] != "default" || len(doc["styles"].([]any)) != 3 {
		t.Fatalf("list: %d %s", code, out)
	}
	code, out, _ = call("--json", "style", "eject", "--dir", root, "compact")
	if code != 0 || !strings.HasSuffix(oneJSON(t, out)["file"].(string), filepath.Join("proofstack-styles", "compact.css")) {
		t.Fatalf("eject: %d %s", code, out)
	}
	if code, _, _ = call("style", "eject", "--dir", root, "compact"); code != 2 {
		t.Fatalf("eject over an edited file exited %d", code)
	}
	if code, _, _ = call("style", "use", "--dir", root, "proofstack-styles/compact.css"); code != 0 {
		t.Fatal("use with a path")
	}
	_, out, _ = call("style", "list", "--dir", root)
	if !strings.Contains(out, "proofstack.config.json") {
		t.Fatalf("list should say where the style is set:\n%s", out)
	}
	if code, out, _ = call("--json", "style", "add", "--dir", root, "--name", "x", "http://example.com/x.css"); code != 2 || !strings.Contains(out, "sha256") {
		t.Fatalf("add without a checksum: %d %s", code, out)
	}
	if err := os.WriteFile(filepath.Join(root, "proofstack-styles", "broken.css"), []byte("@import 'x.css';"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = call("--json", "style", "list", "--dir", root)
	if code != 0 || !strings.Contains(out, `"refused"`) || !strings.Contains(out, "compact") {
		t.Fatalf("a broken file should be listed as refused, not hide the rest: %d %s", code, out)
	}
}

// A run that writes no page doesn't read the style, so a bad style
// setting can't stop the tests.
func TestRunWithoutPagesIgnoresStyle(t *testing.T) {
	t.Setenv(style.EnvVar, "neon")
	dir := copyExample(t)
	tmp := t.TempDir()
	code, _, errOut := call("run", "--style", "neon", "-o", filepath.Join(tmp, "run.json"), dir)
	if code == 2 && strings.Contains(errOut, "neon") {
		t.Fatalf("run with no page failed over the style: %s", errOut)
	}
	code, out, _ := call("--json", "run", "--html", filepath.Join(tmp, "e.html"), "-o", filepath.Join(tmp, "run.json"), dir)
	if code != 2 || !strings.Contains(out, "neon") {
		t.Fatalf("with --html the bad org default should stop the run: %d %s", code, out)
	}
}

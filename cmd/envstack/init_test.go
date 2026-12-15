package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const shopRepo = "../../examples/envstack-init/repos/shop"

func TestInitWritesThenRefuses(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(shopRepo)); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run("init", "--json", "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	doc := oneJSON(t, out)
	if w := doc["written"].([]any); len(w) != 2 || !strings.HasSuffix(w[0].(string), "envstack.yaml") || !strings.HasSuffix(w[1].(string), filepath.Join(".claude", "settings.json")) {
		t.Errorf("written = %v", w)
	}
	if lint := doc["lint"].(map[string]any); lint["errors"].(float64) != 0 {
		t.Errorf("the draft has lint errors: %v", lint)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "envstack.yaml"))

	code, out, _ = run("init", "--json", "--dir", dir)
	if code != exitBadInput || !strings.Contains(out, "already exists") || !strings.Contains(out, "--force") {
		t.Errorf("second init: exit %d, %s", code, out)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "envstack.yaml"))
	if !bytes.Equal(before, after) {
		t.Error("init overwrote the stack file without --force")
	}
	if code, out, _ = run("init", "--json", "--force", "--dir", dir); code != 0 {
		t.Errorf("--force: exit %d, %s", code, out)
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/envstack-init/repos/notes")); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run("init", "--dry-run", "--json", "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	doc := oneJSON(t, out)
	if doc["generated"] != true || !strings.Contains(doc["draft"].(string), "preset: postgres") {
		t.Errorf("want a generated draft with a postgres preset: %v", doc["draft"])
	}
	for _, f := range []string{"envstack.yaml", "compose.yaml", "compose.envstack.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("a dry run wrote %s", f)
		}
	}
}

func TestLintRules(t *testing.T) {
	code, out, _ := run("lint", "--json", "--file", "../../examples/envstack-init/lint/envstack.yaml")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var doc lintDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, p := range doc.Problems {
		rules = append(rules, p.Rule)
		if p.Fix == "" || p.Line == 0 {
			t.Errorf("%s has no fix or line: %+v", p.Rule, p)
		}
	}
	if got := strings.Join(rules, ","); got != "no-healthcheck,no-ready-check,not-covered,secret-value" {
		t.Errorf("rules = %s", got)
	}
	if code, _, _ := run("lint", "--strict", "--file", "../../examples/envstack-init/lint/envstack.yaml"); code != exitBadInput {
		t.Errorf("--strict exit %d", code)
	}
}

func TestLintSecrets(t *testing.T) {
	for v, want := range map[string]bool{
		"ghp_" + strings.Repeat("a", 36): true,
		"${env.TOKEN}":                   false,
		"changeme":                       false,
	} {
		if got := secretValue("NOTE", v) || secretValue("API_TOKEN", v); got != want {
			t.Errorf("%q: got %v", v, got)
		}
	}
}

func TestMCPSession(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"lint","arguments":{"file":"../../examples/envstack-init/lint/envstack.yaml"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"init","arguments":{"dir":"` + shopRepo + `","dry_run":true}}}`,
	}, "\n") + "\n"
	var out, log bytes.Buffer
	if err := serveMCP(strings.NewReader(in), &out, &log); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&out)
	var replies []map[string]any
	for dec.More() {
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		replies = append(replies, m)
	}
	if len(replies) != 4 {
		t.Fatalf("%d replies: %s", len(replies), out.String())
	}
	names := map[string]bool{}
	for _, tl := range replies[1]["result"].(map[string]any)["tools"].([]any) {
		names[tl.(map[string]any)["name"].(string)] = true
	}
	for _, n := range []string{"guide", "init", "lint", "schema", "up", "health", "down", "doctor"} {
		if !names[n] {
			t.Errorf("tools/list has no %s", n)
		}
	}
	text := func(i int) string {
		r := replies[i]["result"].(map[string]any)
		return r["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	if !strings.Contains(text(2), `"rule": "secret-value"`) {
		t.Errorf("lint over mcp: %s", text(2))
	}
	if !strings.Contains(text(3), `"dry_run": true`) || !strings.Contains(text(3), "go: ./cmd/api") {
		t.Errorf("init over mcp: %s", text(3))
	}
}

func TestLintSetKeyMissing(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"config/app.yaml": "db:\n  url: postgres://localhost:5432/app\n",
		"envstack.yaml": "version: 1\nname: keys\nservices:\n  app:\n    command: [sleep, \"60\"]\n    ready: { tcp: true }\n" +
			"    config:\n      file: config/app.yaml\n      pass: { workdir: true }\n      set:\n        db.url: x\n        db.uri: y\n",
	}
	for n, b := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := lintFile(filepath.Join(dir, "envstack.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range doc.Problems {
		if p.Rule == "set-key-missing" {
			got = append(got, p.Path)
		}
	}
	if strings.Join(got, ",") != "$.services.app.config.set.db.uri" {
		t.Errorf("got %v (all: %+v)", got, doc.Problems)
	}
}

// HONEY-245: init can set the look of Proofstack's evidence pages, and
// refuses a style that doesn't exist before writing anything.
func TestInitEvidenceStyle(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(shopRepo)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run("init", "--json", "--evidence-style", "neon", "--dir", dir)
	if code != exitBadInput || !strings.Contains(out, "fix") {
		t.Fatalf("a bad style: exit %d, %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "envstack.yaml")); err == nil {
		t.Fatal("a bad style must stop init before it writes")
	}
	code, out, errOut := run("init", "--json", "--evidence-style", "light", "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if doc := oneJSON(t, out); doc["evidence_style"] != "light" || !strings.Contains(fmt.Sprint(doc["written"]), "proofstack.config.json") {
		t.Fatalf("got %v", doc)
	}
	b, err := os.ReadFile(filepath.Join(dir, "proofstack.config.json"))
	if err != nil || !strings.Contains(string(b), `"evidence_style": "light"`) {
		t.Fatalf("config: %s %v", b, err)
	}
}

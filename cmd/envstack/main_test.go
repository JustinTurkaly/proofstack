package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/schema"
)

func run(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = cli(args, &o, &e)
	return code, o.String(), e.String()
}

// oneJSON fails unless s holds exactly one JSON document.
func oneJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, s)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON document:\n%s", s)
	}
	return v
}

func TestVersionJSON(t *testing.T) {
	code, out, errOut := run("version", "--json")
	if code != exitOK || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	v := oneJSON(t, out)
	s, _ := v["schemas"].(map[string]any)
	if v["version"] == "" || s["stack"] != "envstack.stack/v1" || s["report"] != "envstack.report/v1" {
		t.Fatalf("got %v", v)
	}
	if _, has := v["commit"]; has {
		t.Fatal("commit should be left out when the build has none")
	}
}

func TestVersionCommit(t *testing.T) {
	version, commit = "v0.1.0", "abc1234"
	defer func() { version, commit = "", "" }()
	_, out, _ := run("--json", "version")
	v := oneJSON(t, out)
	if v["version"] != "v0.1.0" || v["commit"] != "abc1234" {
		t.Fatalf("got %v", v)
	}
	_, human, _ := run("version")
	if !strings.HasPrefix(human, "envstack v0.1.0 (abc1234)") {
		t.Fatalf("got %q", human)
	}
}

// Every way a command can fail gives one error document with a fix and
// the documented exit code.
func TestErrors(t *testing.T) {
	cases := []struct {
		args []string
		code int
		msg  string
		fix  string
	}{
		{[]string{"nope"}, exitBadInput, `unknown command "nope"`, "envstack help"},
		{nil, exitBadInput, "no command given", "envstack help"},
		{[]string{"data", "load"}, exitBadInput, "data load needs a dataset", "data datasets"},
		{[]string{"data", "infer", "extra"}, exitBadInput, "data infer takes no arguments", "data infer [--force]"},
		{[]string{"data", "lint", "extra"}, exitBadInput, "data lint takes no arguments", "run envstack data lint"},
		{[]string{"data", "snapshot", "Bad"}, exitBadInput, "must start with a letter", "after_login"},
		{[]string{"ensure"}, exitBadInput, "ensure needs --requires", "requires block"},
		{[]string{"compose"}, exitBadInput, "compose needs show, write or eject", "envstack compose show"},
		{[]string{"compose", "push"}, exitBadInput, `unknown compose subcommand "push"`, "write or eject"},
		{[]string{"init", "extra"}, exitBadInput, `init doesn't take "extra"`, "flags only"},
		{[]string{"version", "--bogus"}, exitBadInput, "flag provided but not defined", "flags"},
		{[]string{"schema", "factories"}, exitBadInput, `unknown schema "factories"`, "use one of: dataset, factory, report, stack"},
		{[]string{"schema", "stack", "report"}, exitBadInput, "too many arguments", "name one schema"},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			code, out, errOut := run(append(c.args, "--json")...)
			if code != c.code {
				t.Fatalf("exit %d, want %d", code, c.code)
			}
			if errOut != "" {
				t.Fatalf("stderr should be empty with --json, got %q", errOut)
			}
			e, _ := oneJSON(t, out)["error"].(map[string]any)
			if e == nil || e["code"] != float64(c.code) ||
				!strings.Contains(fmt.Sprint(e["message"]), c.msg) || !strings.Contains(fmt.Sprint(e["fix"]), c.fix) {
				t.Fatalf("got %s", out)
			}
			// Without --json the same error goes to stderr as text.
			code, out, errOut = run(c.args...)
			if code != c.code || out != "" || !strings.Contains(errOut, "fix: ") {
				t.Fatalf("text mode: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

// Every planned command is named in the help, so the list and the
// milestones can't drift apart.
func TestPlannedCommandsInHelp(t *testing.T) {
	_, out, _ := run("help")
	for cmd, m := range planned {
		if !strings.Contains(out, cmd) {
			t.Errorf("help doesn't mention %s", cmd)
		}
		if !strings.HasPrefix(m, "M") {
			t.Errorf("%s: milestone %q should start with M", cmd, m)
		}
	}
}

func TestSchemaCommand(t *testing.T) {
	for _, name := range []string{"", "stack", "report", "envstack.report/v1"} {
		args := []string{"schema"}
		if name != "" {
			args = append(args, name)
		}
		code, out, _ := run(args...)
		if code != exitOK {
			t.Fatalf("%v: exit %d", args, code)
		}
		v := oneJSON(t, out)
		if v["$schema"] == nil {
			t.Fatalf("%v: not a JSON Schema", args)
		}
		// The printed schema works with the shared validator.
		if _, err := schema.ValidateWith([]byte(out), []byte(`{}`)); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestGuideAndHelp(t *testing.T) {
	_, out, _ := run("guide", "--json")
	g := oneJSON(t, out)
	if !strings.Contains(fmt.Sprint(g["guide"]), "Exit codes") || len(g["steps"].([]any)) == 0 {
		t.Fatalf("got %v", g)
	}
	_, out, _ = run("help", "--json")
	if !strings.Contains(fmt.Sprint(oneJSON(t, out)["usage"]), "envstack version") {
		t.Fatal("help --json has no usage")
	}
	code, out, _ := run("version", "-h")
	if code != exitOK || !strings.Contains(out, "flags for envstack version") {
		t.Fatalf("exit %d, %q", code, out)
	}
}

func TestTakeJSONFlag(t *testing.T) {
	args, on, bad := takeJSONFlag([]string{"--json", "a", "--json=false", "b", "--", "--json"})
	if on || bad != "" || strings.Join(args, " ") != "a b -- --json" {
		t.Fatalf("got %v %v %q", args, on, bad)
	}
	for _, s := range []string{"--json=1", "-json=t", "--json=TRUE"} {
		if _, on, bad := takeJSONFlag([]string{s}); !on || bad != "" {
			t.Errorf("%s: on %v, bad %q", s, on, bad)
		}
	}
	code, out, _ := run("--json=maybe", "version")
	e, _ := oneJSON(t, out)["error"].(map[string]any)
	if code != exitBadInput || e == nil || !strings.Contains(fmt.Sprint(e["fix"]), "--json=false") {
		t.Fatalf("exit %d, %s", code, out)
	}
	if code, out, _ := run("--json=1", "version"); code != exitOK || oneJSON(t, out)["schemas"] == nil {
		t.Fatalf("--json=1: exit %d, %s", code, out)
	}
}

// -h with --json is one JSON document too.
func TestFlagHelpJSON(t *testing.T) {
	code, out, errOut := run("version", "-h", "--json")
	v := oneJSON(t, out)
	if code != exitOK || errOut != "" || v["command"] != "version" || v["flags"] == nil {
		t.Fatalf("exit %d, %s", code, out)
	}
}

// The codes later milestones use map the same way now.
func TestErrorCodes(t *testing.T) {
	if e := asCLIError(fmt.Errorf("start: %w", &errToolMissing{tool: "docker", fix: "install Docker"})); e.Code != exitToolMissing || e.Fix != "install Docker" {
		t.Fatalf("tool missing: %+v", e)
	}
	if e := asCLIError(errUnhealthy); e.Code != exitUnhealthy || !e.shown {
		t.Fatalf("unhealthy: %+v", e)
	}
	if e := asCLIError(errors.New("boom")); e.Code != exitBadInput || e.Fix == "" {
		t.Fatalf("plain error: %+v", e)
	}
}

func TestUpDryRun(t *testing.T) {
	stack := "../../envstack/stackfile/testdata/layered/envstack.yaml"
	code, out, _ := run("up", "--dry-run", "--file", stack, "--instance", "pr-7", "--json")
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	var doc struct {
		DryRun   bool   `json:"dry_run"`
		Project  string `json:"project"`
		Services []struct {
			Name string            `json:"name"`
			Step int               `json:"step"`
			Env  map[string]string `json:"env"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, out)
	}
	if !doc.DryRun || doc.Project != "demo-pr-7" || len(doc.Services) != 4 || doc.Services[3].Name != "web" || doc.Services[3].Step != 2 {
		t.Errorf("plan = %+v", doc)
	}
	if strings.Contains(out, ":demo@") || strings.Contains(out, "dev-token") {
		t.Error("the printed plan shows a password or token")
	}
	if strings.Contains(out, `\u003c`) {
		t.Error("the JSON escapes < and >")
	}

	code, out, _ = run("up", "--dry-run", "--file", stack)
	if code != exitOK || !strings.Contains(out, "Nothing was started") || !strings.Contains(out, "2. web") {
		t.Errorf("text plan, exit %d:\n%s", code, out)
	}
}

func TestUpErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "envstack.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nname: demo\nservices:\n  a:\n    go: ./a\n    needs: [b]\n  b:\n    go: ./b\n    needs: [a]\n  c:\n    gp: ./c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run("up", "--dry-run", "--file", bad, "--json")
	var doc struct {
		Error struct {
			Code     int    `json:"code"`
			Message  string `json:"message"`
			Fix      string `json:"fix"`
			Problems []struct {
				File    string `json:"file"`
				Line    int    `json:"line"`
				Message string `json:"message"`
				Fix     string `json:"fix"`
			} `json:"problems"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if code != exitBadInput || doc.Error.Code != exitBadInput || len(doc.Error.Problems) == 0 || doc.Error.Problems[0].Line != 11 {
		t.Errorf("exit %d, error %+v", code, doc.Error)
	}

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"up", "--dry-run", "--file", filepath.Join(dir, "none.yaml")}, "no stack file at"},
		{[]string{"up", "--dry-run", "--instance", "Bad_Name"}, "isn't a usable name"},
		{[]string{"up", "--wait", "0s"}, "isn't a usable time"},
		{[]string{"up", "extra"}, "doesn't take"},
	}
	for _, c := range cases {
		code, _, errOut := run(c.args...)
		if code != exitBadInput || !strings.Contains(errOut, c.want) || !strings.Contains(errOut, "fix:") {
			t.Errorf("%v: exit %d, stderr %q", c.args, code, errOut)
		}
	}
	// A cycle is reported once the schema problems are gone.
	if err := os.WriteFile(bad, []byte("version: 1\nname: demo\nservices:\n  a:\n    go: ./a\n    needs: [b]\n  b:\n    go: ./b\n    needs: [a]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, errOut := run("up", "--dry-run", "--file", bad)
	if !strings.Contains(errOut, "a → b → a") {
		t.Errorf("cycle not printed: %s", errOut)
	}
}

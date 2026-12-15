package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

func lintFindings(t *testing.T, args ...string) (int, []finding) {
	t.Helper()
	code, out, errOut := call(append([]string{"--json", "lint"}, args...)...)
	var d lintDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("lint answer: %v\n%s%s", err, out, errOut)
	}
	return code, d.Findings
}

func checks(fs []finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Level+" "+f.Check+" "+f.ID)
	}
	return strings.Join(out, "\n")
}

func TestLintExampleHasNoErrors(t *testing.T) {
	code, fs := lintFindings(t, "--to", "curl", example)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, checks(fs))
	}
	if got := checks(fs); got != "warning secret-in-vars api_token" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestLintFindsProblems(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("spec.md", "# T\n\n## Requirements\n\n- **REQ-1** When asked, the API shall answer.\n")
	write("proofstack.json", `{"title":"T","vars":[{"name":"base_url","value":"http://x"},{"name":"api_token","secret":true,"value":"s3cret-value"},{"name":"partner_password","value":"also-secret"}]}`)
	write("vars.env", "base_url=http://x\nsession_key=abc\n")
	// No ids at all, so the reader numbers it SC-1.
	write("a.hurl", "GET {{base_url}}/a\nAuthorization: Bearer abc123\nHTTP 200\n")
	// Repeats SC-1 and covers a requirement the spec doesn't have.
	write("b.hurl", "# @scenario SC-1 covers=REQ-9\n# Again\n\n# @step SC-1.1\n# Get b\nGET {{base_url}}/b\nHTTP 200\n")
	// A cookie is often harmless, so it is only a warning.
	write("c.hurl", "# @scenario SC-10 covers=REQ-1\n# Dark\n\n# @step SC-10.1\n# Get c\nGET {{base_url}}/c\nCookie: theme=dark\nHTTP 200\n")
	code, fs := lintFindings(t, dir)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	got := checks(fs)
	for _, want := range []string{
		"error missing-id SC-1", "error missing-id SC-1.1", "error duplicate-id SC-1", "error duplicate-id SC-1.1",
		"error unknown-requirement SC-1", "error credential-in-test SC-1.1", "error secret-in-config api_token",
		"error secret-in-config partner_password", "warning credential-in-test SC-10.1",
		"warning no-covers SC-1", "warning secret-in-vars session_key",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got+"\n", "missing-id SC-10\n") || strings.Contains(got, "missing-id SC-10.1") {
		t.Errorf("SC-10 is written in its file:\n%s", got)
	}
	for _, f := range fs {
		if strings.Contains(f.Message+f.Fix, "s3cret") || strings.Contains(f.Message+f.Fix, "also-secret") {
			t.Errorf("a finding prints a secret value: %+v", f)
		}
		if f.Fix == "" || f.Message == "" {
			t.Errorf("%s %s has no message or fix", f.Check, f.ID)
		}
	}
	if fs[len(fs)-1].Level != levelWarning {
		t.Error("errors should come before warnings")
	}
	if code, out, _ := call("lint", dir); code != 1 || !strings.Contains(out, "fix: ") {
		t.Fatalf("human output: exit %d\n%s", code, out)
	}
}

func TestHasID(t *testing.T) {
	for _, c := range []struct {
		text, id string
		want     bool
	}{
		{"# @scenario SC-1 covers=REQ-1", "SC-1", true},
		{"# @step SC-1.1", "SC-1", false},
		{"# @scenario SC-10", "SC-1", false},
		{"SC-1", "SC-1", true},
		{"# @scenario SC-10\n# @scenario SC-1\n", "SC-1", true},
		{"xSC-1", "SC-1", false},
	} {
		if got := hasID(c.text, c.id); got != c.want {
			t.Errorf("hasID(%q, %q) = %v", c.text, c.id, got)
		}
	}
}

func TestLintCapsGap(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{{ID: "SC-1.1", Kind: "wait", Wait: &plan.Wait{}}}}}}
	fs := lintCaps("hurl", hurl.Backend{}.Caps(), p)
	if len(fs) != 1 || fs[0].Check != "caps-gap" || !strings.Contains(fs[0].Message, "kind wait") {
		t.Fatalf("got %+v", fs)
	}
}

// A Playwright step that calls a shared helper reads back as native
// Playwright code. Lint passes it where the format claims kind native, and
// still reports what the format doesn't claim (HONEY-229).
func TestLintCapsNativeHelperStep(t *testing.T) {
	caps := plan.Caps{Kinds: []string{"ui", "native"}, Subjects: []string{"element", "native"}, Ops: []string{"native"}}
	helper := plan.Step{ID: "SC-1.1", Kind: plan.KindNative, Native: &plan.Native{Format: "playwright", Code: "await openForm(page);"}}
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{helper}}}}
	if fs := lintCaps("playwright", caps, p); len(fs) != 0 {
		t.Fatalf("helper step: got %+v", fs)
	}
	p.Scenarios[0].Steps = append(p.Scenarios[0].Steps, plan.Step{ID: "SC-1.2", Kind: plan.KindHTTP, Request: &plan.Request{Method: "GET", URL: "/"}})
	fs := lintCaps("playwright", caps, p)
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "needs kind http") || strings.Contains(fs[0].Message, "native") {
		t.Fatalf("unclaimed kind: got %+v", fs)
	}
	// Native code from another format is still a gap.
	p.Scenarios[0].Steps = []plan.Step{{ID: "SC-1.1", Kind: plan.KindNative, Native: &plan.Native{Format: "hurl", Code: "GET /"}}}
	if fs := lintCaps("playwright", caps, p); len(fs) != 1 || !strings.Contains(fs[0].Message, "native hurl") {
		t.Fatalf("hurl code in playwright: got %+v", fs)
	}
}

func TestGuide(t *testing.T) {
	code, out, _ := call("--json", "guide")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var d guideDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	// Every command the guide names must exist.
	re := regexp.MustCompile(`proofstack ([a-z]+(?: read| show)?)`)
	for _, m := range re.FindAllStringSubmatch(d.Guide+strings.Join(d.Steps, "\n"), -1) {
		if c, _, _ := call(append(strings.Fields(m[1]), "--help")...); c != 0 {
			t.Errorf("the guide names %q, which isn't a command", m[1])
		}
	}
	if code, out, _ := call("guide"); code != 0 || !strings.HasPrefix(out, "Proofstack:") {
		t.Fatalf("plain guide: exit %d\n%s", code, out)
	}
}

// mcpSession sends requests to the MCP server and returns its answers by id.
func mcpSession(t *testing.T, reqs ...string) map[string]rpcMessage {
	t.Helper()
	var out strings.Builder
	if err := serveMCP(strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	got := map[string]rpcMessage{}
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var m rpcMessage
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("not JSON-RPC: %v\n%s", err, sc.Text())
		}
		got[string(m.ID)] = m
	}
	return got
}

func toolText(t *testing.T, m rpcMessage) (string, bool) {
	t.Helper()
	r, _ := m.Result.(map[string]any)
	content, _ := r["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("no content: %+v", m)
	}
	first, _ := content[0].(map[string]any)
	isErr, _ := r["isError"].(bool)
	return first["text"].(string), isErr
}

func TestMCP(t *testing.T) {
	dir := copyExample(t)
	call_ := func(id int, tool string, args map[string]any) string {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": map[string]any{"name": tool, "arguments": args}})
		return string(b)
	}
	got := mcpSession(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call_(3, "status", map[string]any{"dir": dir}),
		call_(4, "lint", map[string]any{"dir": dir, "to": []any{"curl"}}),
		call_(5, "show", map[string]any{"id": "SC-9", "dir": dir}),
		call_(6, "schema", map[string]any{"name": "plan", "extra": true}),
		call_(7, "nope", map[string]any{}),
		`not json`,
		`{"jsonrpc":"2.0","id":8,"method":"ping"}`,
	)
	if len(got) != 9 { // 10 lines; the notification gets no answer
		t.Errorf("got %d answers, want 9: %v", len(got), got)
	}
	init, _ := got["1"].Result.(map[string]any)
	if init["protocolVersion"] != "2025-03-26" {
		t.Errorf("initialize: %+v", got["1"])
	}
	list, _ := got["2"].Result.(map[string]any)
	tools, _ := list["tools"].([]any)
	if len(tools) != len(mcpTools) {
		t.Errorf("tools/list gave %d tools", len(tools))
	}
	// Same answers as --json.
	for id, args := range map[string][]string{"3": {"--json", "status", dir}, "4": {"--json", "lint", "-to=curl", dir}} {
		text, isErr := toolText(t, got[id])
		_, want, _ := call(args...)
		if isErr || text != strings.TrimSpace(want) {
			t.Errorf("tool call %s differs from %v:\n%s\n---\n%s", id, args, text, want)
		}
	}
	if text, isErr := toolText(t, got["5"]); !isErr || !strings.Contains(text, `"fix"`) {
		t.Errorf("an unknown id should be an error with a fix: %s", text)
	}
	if text, isErr := toolText(t, got["6"]); !isErr || !strings.Contains(text, "unknown argument") {
		t.Errorf("an unknown argument should be refused: %s", text)
	}
	if got["7"].Error == nil || got["null"].Error == nil || got["8"].Error != nil {
		t.Errorf("unknown tool, bad line, ping: %+v %+v %+v", got["7"], got["null"], got["8"])
	}
}

// The JSON-RPC edge cases: batches, ids without methods, null ids, valid
// JSON that isn't a request, responses to us and a line longer than any
// scanner buffer.
func TestMCPProtocolEdges(t *testing.T) {
	long := `{"jsonrpc":"2.0","id":9,"method":"ping","params":{"pad":"` + strings.Repeat("x", 20<<20) + `"}}`
	var out strings.Builder
	in := strings.Join([]string{
		`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"nope"}]`,
		`[{"jsonrpc":"2.0","method":"notifications/initialized"}]`,
		`[]`,
		`{"jsonrpc":"2.0","id":3}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`42`,
		`{"jsonrpc":"2.0","id":4,"result":{}}`,
		long,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`, // no newline at the end
	}, "\n")
	if err := serveMCP(strings.NewReader(in), &out, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := []string{
		`[{"jsonrpc":"2.0","id":1,"result":{}},{"jsonrpc":"2.0","id":2,"error":{"code":-32601,"message":"method \"nope\" not supported"}}]`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"an empty batch"}}`,
		`{"jsonrpc":"2.0","id":3,"error":{"code":-32600,"message":"a request needs a method"}}`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"a request id can't be null"}}`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"not a JSON-RPC 2.0 message"}}`,
		`{"jsonrpc":"2.0","id":9,"result":{}}`,
		`{"jsonrpc":"2.0","id":5,"result":{}}`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("answers:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// Every command an agent can run has a tool, and every tool's flags exist.
func TestMCPToolsMatchCommands(t *testing.T) {
	names := map[string]bool{}
	for _, tl := range mcpTools {
		names[strings.Join(tl.Command, "_")] = true
		for _, p := range tl.Params {
			if p.Flag == "" {
				continue
			}
			if _, out, _ := call(append(tl.Command, "--help")...); !strings.Contains(out, "-"+p.Flag+" ") && !strings.Contains(out, "-"+p.Flag+"\n") {
				t.Errorf("tool %s: proofstack %s has no -%s flag", tl.Name, strings.Join(tl.Command, " "), p.Flag)
			}
		}
	}
	re := regexp.MustCompile(`(?m)^  ([a-z]+)\b(?: (read|write|show|collect|report|approve|check|list|use|eject|add)\b)?`)
	for _, m := range re.FindAllStringSubmatch(usageText, -1) {
		cmd := m[1]
		if m[2] != "" {
			cmd += "_" + m[2]
		}
		if cmd == "serve" || cmd == "mcp" {
			continue
		}
		if !names[cmd] {
			t.Errorf("proofstack %s has no MCP tool", strings.ReplaceAll(cmd, "_", " "))
		}
	}
}

// The Claude Code plugin's skills run only proofstack commands, and only
// ones that exist with the flags they use.
func TestPluginSkills(t *testing.T) {
	root := filepath.Join("..", "..", "agents", "claude-code")
	for _, f := range []string{
		filepath.Join(root, ".claude-plugin", "plugin.json"),
		filepath.Join(root, ".mcp.json"),
		filepath.Join("..", "..", ".claude-plugin", "marketplace.json"),
	} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	all, _ := filepath.Glob(filepath.Join(root, "skills", "*", "SKILL.md"))
	var skills []string
	for _, s := range all {
		// The stack-* skills run envstack and are checked in cmd/envstack.
		if !strings.HasPrefix(filepath.Base(filepath.Dir(s)), "stack-") {
			skills = append(skills, s)
		}
	}
	if len(skills) != 6 {
		t.Fatalf("want the scope, plan, verify, features, review and explain skills, got %v", skills)
	}
	front := regexp.MustCompile(`(?s)\A---\nname: ([a-z-]+)\ndescription: ([^\n]+)\n(?:[a-z-]+: [^\n]+\n)*---\n`)
	block := regexp.MustCompile("(?s)```sh\n(.*?)```")
	for _, s := range skills {
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		m := front.FindSubmatch(b)
		if m == nil || string(m[1]) != filepath.Base(filepath.Dir(s)) {
			t.Errorf("%s: frontmatter needs name (the folder's name) and description", s)
		}
		for _, bl := range block.FindAllSubmatch(b, -1) {
			for _, line := range strings.Split(strings.TrimSpace(string(bl[1])), "\n") {
				line = strings.TrimSpace(line)
				fields := strings.Fields(line)
				// The explain skill also runs envstack explain and envstack
				// guide, which cmd/envstack tests.
				if filepath.Base(filepath.Dir(s)) == "explain" && regexp.MustCompile(`^envstack (explain|guide)( [a-z]+)?( --json)?$`).MatchString(line) {
					continue
				}
				if len(fields) < 2 || fields[0] != "proofstack" {
					t.Errorf("%s runs something other than proofstack: %q", s, line)
					continue
				}
				// Check the command and its flags exist: same command, --help.
				cmd := []string{fields[1]}
				if fields[1] == "spec" || fields[1] == "usage" || fields[1] == "lock" || fields[1] == "style" {
					cmd = []string{fields[1], fields[2]}
				}
				_, help, _ := call(append(append([]string{}, cmd...), "--help")...)
				if !strings.HasPrefix(help, "flags for proofstack") {
					t.Errorf("%s: %q is not a command", s, strings.Join(cmd, " "))
					continue
				}
				for _, f := range fields[len(cmd)+1:] {
					if strings.HasPrefix(f, "-") && f != "--json" &&
						!regexp.MustCompile(`(?m)^\s+-`+regexp.QuoteMeta(strings.TrimLeft(f, "-"))+`(\s|$)`).MatchString(help) {
						t.Errorf("%s: proofstack %s has no %s flag", s, strings.Join(cmd, " "), f)
					}
				}
			}
		}
	}
}

// Emitting the same plan again keeps an approval; emitting a changed plan
// drops it, since the reviewed tests are no longer the ones that will run.
func TestEmitKeepsApprovalOnlyForTheSameTests(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "t")
	planFile := filepath.Join(example, "ir", "plan.json")
	emit := func(planPath string) map[string]any {
		t.Helper()
		code, out, errOut := call("emit", "--to", "hurl", "-o", dir, "--json", planPath)
		if code != 0 {
			t.Fatalf("emit: exit %d\n%s%s", code, out, errOut)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	status := func() plan.Meta {
		t.Helper()
		m, err := plan.ReadMeta(dir)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	emit(planFile)
	approve(t, dir)
	m := status()
	m.Note = "Approve with the plan-approved label."
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, plan.MetaFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if doc := emit(planFile); doc["status_cleared"] != nil {
		t.Fatalf("same plan cleared the status: %v", doc)
	}
	if m := status(); m.Status != "Approved · v3" || m.Note == "" {
		t.Fatalf("after a second emit: status %q, note %q", m.Status, m.Note)
	}

	var p map[string]any
	b, _ = os.ReadFile(planFile)
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	p["scenarios"].([]any)[0].(map[string]any)["title"] = "Happy path, renamed"
	changed := filepath.Join(t.TempDir(), "plan.json")
	b, _ = json.Marshal(p)
	if err := os.WriteFile(changed, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if doc := emit(changed); doc["status_cleared"] != "Approved · v3" {
		t.Fatalf("changed plan: status_cleared = %v", doc["status_cleared"])
	}
	if m := status(); m.Status != "" || m.Note == "" {
		t.Fatalf("after a changed emit: status %q, note %q (want no status, note kept)", m.Status, m.Note)
	}

	// Same tests, another target: the approval goes too.
	emit(planFile)
	approve(t, dir)
	p["scenarios"].([]any)[0].(map[string]any)["title"] = "Happy path: create, sync and check the partner"
	p["vars"].([]any)[0].(map[string]any)["value"] = "https://prod.example"
	b, _ = json.Marshal(p)
	if err := os.WriteFile(changed, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if doc := emit(changed); doc["status_cleared"] != "Approved · v3" {
		t.Fatalf("new base_url: status_cleared = %v", doc["status_cleared"])
	}

	// A broken proofstack.json doesn't stop emit from replacing it.
	if err := os.WriteFile(filepath.Join(dir, plan.MetaFile), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	emit(planFile)
	if m := status(); m.Title == "" {
		t.Fatal("emit didn't replace a broken proofstack.json")
	}
}

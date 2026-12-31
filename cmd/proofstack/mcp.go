package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// The MCP server speaks JSON-RPC 2.0, one message per line on stdin and
// stdout. Each tool runs the CLI command of the same name with --json, so
// the tools and the commands can't drift apart.

// mcpProtocols are the protocol versions this server answers to.
var mcpProtocols = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// mcpParam is one tool argument and how it becomes a command-line argument.
type mcpParam struct {
	Name     string
	Type     string // string, boolean or array (of strings)
	Flag     string // "" for a positional argument
	Required bool
	About    string
	Enum     []string
}

type mcpTool struct {
	Name    string
	Command []string
	About   string
	Params  []mcpParam
}

var (
	pDir   = mcpParam{Name: "dir", Type: "string", Required: true, About: "test folder"}
	pRun   = mcpParam{Name: "run", Type: "string", Flag: "run", About: "Run IR file to read (default DIR/.proofstack/run.json)"}
	pOut   = func(about string) mcpParam { return mcpParam{Name: "output", Type: "string", Flag: "o", About: about} }
	pTo    = mcpParam{Name: "to", Type: "string", Flag: "to", About: "test format to write, such as hurl or curl (default hurl)"}
	pFiles = func(about string) mcpParam {
		return mcpParam{Name: "files", Type: "array", Required: true, About: about}
	}
)

// mcpTools lists every command an agent can call. serve and mcp are left
// out: they keep running.
var mcpTools = []mcpTool{
	{Name: "guide", Command: []string{"guide"}, About: "A short how-to for the whole loop. Read it first."},
	{Name: "explain", Command: []string{"explain"}, About: "Everything proofstack can do, by area, each with the command that does it and its MCP tool.",
		Params: []mcpParam{{Name: "topic", Type: "string", About: "keep only what matches, such as replay or lock"}}},
	{Name: "status", Command: []string{"status"}, About: "Where the loop stands for a test folder, and the next command to run.",
		Params: []mcpParam{{Name: "dir", Type: "string", About: "test folder (default .)"}, pRun}},
	{Name: "show", Command: []string{"show"}, About: "One requirement, scenario or step in full, with its latest result.",
		Params: []mcpParam{{Name: "id", Type: "string", Required: true, About: "such as REQ-1, SC-2 or SC-2.1"}, {Name: "dir", Type: "string", About: "test folder (default .)"}, pRun}},
	{Name: "replay_show", Command: []string{"replay", "show"}, About: "The Go code a step's request ran, recorded by run --replay: each line, with the values in scope.",
		Params: []mcpParam{pDir, {Name: "step", Type: "string", Required: true, About: "step id, such as SC-1.2"}, pRun,
			{Name: "from", Type: "integer", Flag: "from", About: "first stop to show (default 0)"},
			{Name: "limit", Type: "integer", Flag: "limit", About: "most stops to show (default all)"}}},
	{Name: "coverage", Command: []string{"coverage"}, About: "Every requirement, what covers it and how it did; with features, also the user-facing features with no requirement or plan. Exit 1 on any gap.",
		Params: []mcpParam{{Name: "dir", Type: "string", About: "test folder (may be left out when features is given)"}, {Name: "spec", Type: "string", Flag: "spec", About: "requirements file (default: the folder's spec)"}, pRun,
			{Name: "features", Type: "string", Flag: "features", About: "features folder, with a README.md and one file per feature"}}},
	{Name: "spec_read", Command: []string{"spec", "read"}, About: "Read EARS Markdown or Gherkin into Spec IR, with any issues found.",
		Params: []mcpParam{pFiles("spec files"), {Name: "from", Type: "string", Flag: "from", Enum: []string{"ears", "gherkin"}, About: "spec format (default: by file name)"},
			{Name: "strict", Type: "boolean", Flag: "strict", About: "fail if the files have any issues"}}},
	{Name: "spec_write", Command: []string{"spec", "write"}, About: "Write Spec IR back out as EARS or Gherkin.",
		Params: []mcpParam{{Name: "file", Type: "string", Required: true, About: "Spec IR JSON file"},
			{Name: "to", Type: "string", Flag: "to", Enum: []string{"ears", "gherkin"}, About: "spec format (default ears)"}, pOut("file to write")}},
	{Name: "emit", Command: []string{"emit"}, About: "Write a Plan IR file out as native test files, after checking the format can run every step.",
		Params: []mcpParam{{Name: "file", Type: "string", Required: true, About: "Plan IR JSON file"}, pTo, {Name: "source_only", Type: "boolean", Flag: "source-only", About: "with to curl: keep the plan in place of the scripts, which are then made at each run"}, pOut("folder to write the tests to (default .)")}},
	{Name: "read", Command: []string{"read"}, About: "Read a folder of native test files back into Plan IR.",
		Params: []mcpParam{pDir, {Name: "from", Type: "string", Flag: "from", About: "test format (default: found from the files)"}}},
	{Name: "lint", Command: []string{"lint"}, About: "Check a test folder for missing or repeated ids, secrets written in files, and steps a format can't run. Exit 1 on errors.",
		Params: []mcpParam{pDir, {Name: "to", Type: "array", Flag: "to", About: "other test formats to check against"}}},
	{Name: "findings", Command: []string{"findings"}, About: "Rerun a proven-only review's findings: keep the ones whose command still breaks the output the PR's intent requires, merge shared root causes, drop remarks and findings that don't reproduce. Exit 1 while any finding is kept.",
		Params: []mcpParam{{Name: "file", Type: "string", Required: true, About: "findings JSON file (schema proofstack.findings/v1)"},
			{Name: "dir", Type: "string", Flag: "dir", About: "folder to run each command in (default .)"},
			{Name: "markdown", Type: "string", Flag: "markdown", About: "also write the PR comment to this file"}}},
	{Name: "usage_collect", Command: []string{"usage", "collect"}, About: "What a PR cost to build: the agent's model calls, tokens and session time on a branch, read from its session logs, with the PR's CI minutes. Never estimates; what isn't measured is listed as unknown.",
		Params: []mcpParam{{Name: "branch", Type: "string", Flag: "branch", About: "the PR's branch (default: the current git branch)"},
			{Name: "logs", Type: "string", Flag: "logs", About: "folder of agent session logs (default ~/.claude/projects)"},
			{Name: "pr", Type: "integer", Flag: "pr", About: "the PR's number"},
			{Name: "ci", Type: "string", Flag: "ci", About: "the PR's CI minutes, from scripts/actions-cost --pr N --json"},
			pOut("file to write (default usage/BRANCH.json; - writes nothing)"),
			{Name: "markdown", Type: "string", Flag: "markdown", About: "also write the Agent usage lines for the PR description to this file"}}},
	{Name: "usage_report", Command: []string{"usage", "report"}, About: "Total usage files by PR, ticket, day or project, to compare cost before and after a change.",
		Params: []mcpParam{{Name: "files", Type: "array", About: "usage files or folders (default usage)"},
			{Name: "by", Type: "string", Flag: "by", About: "group by", Enum: []string{"pr", "ticket", "day", "project"}},
			{Name: "tz", Type: "string", Flag: "tz", About: "time zone days start in (default UTC)"}}},
	{Name: "style", Command: []string{"style", "list"}, About: "List the page styles this repo can use (built-in and in proofstack-styles/) and which one its plan, evidence and index pages use.",
		Params: []mcpParam{{Name: "dir", Type: "string", Flag: "dir", About: "a folder in the repo (default .)"}}},
	{Name: "style_use", Command: []string{"style", "use"}, About: "Set the repo's page style in proofstack.config.json, after checking it loads. Ask the person which style they want first.",
		Params: []mcpParam{{Name: "style", Type: "string", Required: true, About: "a built-in name (default, light, compact), a name in proofstack-styles/, or a .css file"},
			{Name: "dir", Type: "string", Flag: "dir", About: "a folder in the repo (default .)"}}},
	{Name: "style_eject", Command: []string{"style", "eject"}, About: "Copy a built-in style into proofstack-styles/NAME.css to edit; the file then replaces the built-in in this repo.",
		Params: []mcpParam{{Name: "style", Type: "string", About: "built-in style to copy (default: the repo's current style)"},
			{Name: "dir", Type: "string", Flag: "dir", About: "a folder in the repo (default .)"},
			{Name: "force", Type: "boolean", Flag: "force", About: "replace the file if it is already there"}}},
	{Name: "style_add", Command: []string{"style", "add"}, About: "Download a style preset into proofstack-styles/, pinned by its SHA-256. Only for a URL and checksum the person gave.",
		Params: []mcpParam{{Name: "source", Type: "string", Required: true, About: "https URL or file of the preset"},
			{Name: "name", Type: "string", Flag: "name", Required: true, About: "name to save it under"},
			{Name: "sha256", Type: "string", Flag: "sha256", Required: true, About: "the preset's SHA-256"},
			{Name: "use", Type: "boolean", Flag: "use", About: "also make it the repo's style"},
			{Name: "dir", Type: "string", Flag: "dir", About: "a folder in the repo (default .)"}}},
	{Name: "lock_approve", Command: []string{"lock", "approve"}, About: "Fingerprint spec and plan files a person approved in proofstack.lock.json, with who approved them. Only for a person's approval: an agent never approves its own changes.",
		Params: []mcpParam{pFiles("spec and plan files or folders"), {Name: "by", Type: "string", Flag: "by", Required: true, About: "the person approving"},
			{Name: "mode", Type: "string", Flag: "mode", About: "set the repo's mode: flexible or strict"},
			{Name: "lock", Type: "string", Flag: "lock", About: "lock file (default proofstack.lock.json)"},
			{Name: "root", Type: "string", Flag: "root", About: "the repo's root (default .)"}}},
	{Name: "lock_check", Command: []string{"lock", "check"}, About: "List the approved specs and plans a PR added, changed or removed, by requirement. In strict mode, exit 1 when there are changes no person approved.",
		Params: []mcpParam{{Name: "base", Type: "string", Flag: "base", About: "read the lock file as it is on this git ref, such as origin/main"},
			{Name: "branch", Type: "string", Flag: "branch", About: "the branch, for the lock's overrides"},
			{Name: "env", Type: "string", Flag: "env", About: "the environment, for the lock's overrides"},
			{Name: "approved_by", Type: "string", Flag: "approved-by", About: "the person who approved this PR's spec and plan changes"},
			{Name: "markdown", Type: "string", Flag: "markdown", About: "also write the PR comment's section to this file"},
			{Name: "lock", Type: "string", Flag: "lock", About: "lock file (default proofstack.lock.json)"},
			{Name: "root", Type: "string", Flag: "root", About: "the repo's root (default .)"}}},
	{Name: "plan", Command: []string{"plan"}, About: "Write the plan page for review, as one HTML file.",
		Params: []mcpParam{pDir, pOut("file to write (default plan.html)")}},
	{Name: "run", Command: []string{"run"}, About: "Run the tests and save Run IR. Returns a summary and only the failing steps. Exit 1 when tests failed.",
		Params: []mcpParam{pDir, pOut("file to save the Run IR to (default DIR/.proofstack/run.json)"),
			{Name: "html", Type: "string", Flag: "html", About: "also write the evidence page to this file"},
			{Name: "vars", Type: "string", Flag: "vars", About: "variables file (default vars.env in the folder)"},
			{Name: "commit", Type: "string", Flag: "commit", About: "commit under test, saved with the run"},
			{Name: "mutation", Type: "string", Flag: "mutation", About: "a file from proofstack mutate, shown on the evidence page"}}},
	{Name: "evidence", Command: []string{"evidence"}, About: "Write the evidence page for a saved run.",
		Params: []mcpParam{{Name: "file", Type: "string", Required: true, About: "Run IR JSON file"}, pOut("file to write"),
			{Name: "plan", Type: "string", Flag: "plan", About: "test folder, so steps also show the request they sent"},
			{Name: "mutation", Type: "string", Flag: "mutation", About: "a file from proofstack mutate, shown on the page"}}},
	{Name: "gallery", Command: []string{"gallery"}, About: "Put a folder of PNG pictures on one page; with before, compare each with an older one and list what changed.",
		Params: []mcpParam{{Name: "dir", Type: "string", Required: true, About: "folder of pictures"}, {Name: "before", Type: "string", Flag: "before", About: "older folder of the same pictures"},
			{Name: "title", Type: "string", Flag: "title", About: "the page's title"}, pOut("folder to write the page to (default gallery)")}},
	{Name: "publish", Command: []string{"publish"}, About: "Copy plan and evidence pages into a static site folder, with stable links and an index page per ticket.",
		Params: []mcpParam{pFiles("plan and evidence pages"), {Name: "site", Type: "string", Flag: "site", About: "site folder (default site)"},
			{Name: "ticket", Type: "string", Flag: "ticket", About: "ticket key (default: the one the pages name)"},
			{Name: "base_url", Type: "string", Flag: "base-url", About: "the site's address, for full links"}}},
	{Name: "formats", Command: []string{"formats"}, About: "List spec and test formats, plugins included, with what each test format can check."},
	{Name: "conformance", Command: []string{"conformance"}, About: "Hold a test format to the kitchen-sink suite.",
		Params: []mcpParam{{Name: "format", Type: "string", Flag: "format", Required: true, About: "test format, such as hurl"},
			{Name: "keep", Type: "string", Flag: "keep", About: "folder to keep the emitted tests in"}}},
	{Name: "mutate", Command: []string{"mutate"}, About: "Mutation testing: make small changes to the code the tests cover, one at a time, rerun the test folder after each, and mark a requirement weakly proven when none of its linked tests fails on any change.",
		Params: []mcpParam{pDir, {Name: "src", Type: "array", Flag: "src", Required: true, About: "source files to change, as FILE or REQ-1,REQ-2=FILE"},
			{Name: "max", Type: "string", Flag: "max", About: "most changes to try in each file (default 40)"},
			{Name: "timeout", Type: "string", Flag: "timeout", About: "longest one run may take, such as 2m"},
			pOut("file to save the result to (default DIR/.proofstack/mutation.json)"),
			{Name: "markdown", Type: "string", Flag: "markdown", About: "also write the PR comment to this file"},
			{Name: "fail_weak", Type: "boolean", Flag: "fail-weak", About: "exit 1 when a requirement is only weakly proven"}}},
	{Name: "validate", Command: []string{"validate"}, About: "Check Spec, Plan or Run IR files against their schemas.",
		Params: []mcpParam{pFiles("IR files")}},
	{Name: "version", Command: []string{"version"}, About: "This build's version and the model schema versions it reads and writes."},
	{Name: "schema", Command: []string{"schema"}, About: "Print a JSON Schema: spec, plan or run.",
		Params: []mcpParam{{Name: "name", Type: "string", Required: true, Enum: []string{"spec", "plan", "run"}, About: "which schema"}}},
}

// args turns a tool's arguments into the command's arguments.
func (t mcpTool) args(in map[string]any) ([]string, error) {
	known := map[string]bool{}
	var flags, pos []string
	for _, p := range t.Params {
		known[p.Name] = true
		v, ok := in[p.Name]
		if !ok || v == nil {
			if p.Required {
				return nil, fmt.Errorf("%s is required", p.Name)
			}
			continue
		}
		var vals []string
		switch p.Type {
		case "boolean":
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("%s must be true or false", p.Name)
			}
			if b {
				flags = append(flags, "--"+p.Flag)
			}
			continue
		case "array":
			list, ok := v.([]any)
			if !ok {
				return nil, fmt.Errorf("%s must be a list of strings", p.Name)
			}
			for _, x := range list {
				s, ok := x.(string)
				if !ok {
					return nil, fmt.Errorf("%s must be a list of strings", p.Name)
				}
				vals = append(vals, s)
			}
			if p.Required && len(vals) == 0 {
				return nil, fmt.Errorf("%s needs at least one value", p.Name)
			}
		default:
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be a string", p.Name)
			}
			vals = []string{s}
		}
		for _, s := range vals {
			if p.Flag != "" {
				flags = append(flags, "-"+p.Flag+"="+s)
				continue
			}
			if strings.HasPrefix(s, "-") {
				return nil, fmt.Errorf("%s %q can't start with -; write it as ./%s", p.Name, s, s)
			}
			pos = append(pos, s)
		}
	}
	for k := range in {
		if !known[k] {
			return nil, fmt.Errorf("unknown argument %q", k)
		}
	}
	out := append([]string{"--json"}, t.Command...)
	return append(append(out, flags...), pos...), nil
}

func (t mcpTool) schema() map[string]any {
	props := map[string]any{}
	required := []string{}
	for _, p := range t.Params {
		s := map[string]any{"type": p.Type, "description": p.About}
		if p.Type == "array" {
			s["items"] = map[string]any{"type": "string"}
		}
		if p.Enum != nil {
			s["enum"] = p.Enum
		}
		props[p.Name] = s
		if p.Required {
			required = append(required, p.Name)
		}
	}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (a *app) mcp(args []string) error {
	if _, err := a.flags(newFlags("mcp"), args); err != nil {
		return err
	}
	if a.json {
		return badInput("run proofstack mcp without --json; it speaks MCP on stdin and stdout", "mcp takes no --json")
	}
	return serveMCP(os.Stdin, a.out, a.log)
}

// serveMCP answers MCP requests from in until it closes: one JSON-RPC
// message (or, for 2025-03-26 clients, one batch array) per line, with no
// limit on a line's length.
func serveMCP(in io.Reader, out, log io.Writer) error {
	r := bufio.NewReader(in)
	enc := json.NewEncoder(out)
	for {
		line, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if resp := mcpLine(bytes.TrimSpace(line), log); resp != nil {
				if err := enc.Encode(resp); err != nil {
					return err
				}
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// mcpLine answers one line: a response, a batch of responses, or nil when
// there is nothing to answer (notifications, and responses to us).
func mcpLine(line []byte, log io.Writer) any {
	if line[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(line, &batch); err != nil {
			return rpcFail(nil, -32700, "not valid JSON")
		}
		if len(batch) == 0 {
			return rpcFail(nil, -32600, "an empty batch")
		}
		var out []any
		for _, b := range batch {
			if resp := mcpMessage(b, log); resp != nil {
				out = append(out, resp)
			}
		}
		if out == nil {
			return nil
		}
		return out
	}
	if !json.Valid(line) {
		return rpcFail(nil, -32700, "not valid JSON")
	}
	return mcpMessage(line, log)
}

func mcpMessage(raw json.RawMessage, log io.Writer) any {
	var m rpcMessage
	if err := json.Unmarshal(raw, &m); err != nil || m.JSONRPC != "2.0" {
		return rpcFail(nil, -32600, "not a JSON-RPC 2.0 message")
	}
	switch {
	case m.Method == "" && (m.Result != nil || m.Error != nil):
		return nil // a response to us: nothing to answer
	case m.Method == "":
		return rpcFail(m.ID, -32600, "a request needs a method")
	case m.ID == nil:
		return nil // a notification
	case string(m.ID) == "null":
		return rpcFail(nil, -32600, "a request id can't be null")
	}
	result, rerr := mcpHandle(m.Method, m.Params, log)
	return rpcMessage{JSONRPC: "2.0", ID: m.ID, Result: result, Error: rerr}
}

func rpcFail(id json.RawMessage, code int, msg string) rpcMessage {
	if id == nil {
		id = json.RawMessage("null")
	}
	return rpcMessage{JSONRPC: "2.0", ID: id, Error: &rpcError{code, msg}}
}

func mcpHandle(method string, params json.RawMessage, log io.Writer) (any, *rpcError) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		v := mcpProtocols[0]
		if contains(mcpProtocols, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "proofstack", "version": buildVersion()},
			"instructions":    "Call the guide tool first: it explains the loop from requirements to evidence in a few lines.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		tools := make([]map[string]any, len(mcpTools))
		for i, t := range mcpTools {
			tools[i] = map[string]any{"name": t.Name, "description": t.About, "inputSchema": t.schema()}
		}
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{-32602, "tools/call needs a name and arguments"}
		}
		for _, t := range mcpTools {
			if t.Name == p.Name {
				return callTool(t, p.Arguments, log), nil
			}
		}
		return nil, &rpcError{-32602, fmt.Sprintf("unknown tool %q", p.Name)}
	}
	return nil, &rpcError{-32601, fmt.Sprintf("method %q not supported", method)}
}

// callTool runs the tool's command and returns its JSON answer. Exit 1
// (tests failed, or gaps found) is an answer, not an error.
func callTool(t mcpTool, in map[string]any, log io.Writer) map[string]any {
	args, err := t.args(in)
	if err != nil {
		doc, _ := json.Marshal(map[string]any{"error": cliError{Code: 2, Message: err.Error(),
			Fix: "call tools/list to see this tool's arguments"}})
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(doc)}}, "isError": true}
	}
	var stdout bytes.Buffer
	code := cli(args, &stdout, log)
	content := []any{map[string]any{"type": "text", "text": strings.TrimSpace(stdout.String())}}
	if code == 1 {
		content = append(content, map[string]any{"type": "text", "text": "exit 1: tests failed or problems were found (see above)"})
	}
	return map[string]any{"content": content, "isError": code >= 2}
}

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// envstack mcp speaks MCP (JSON-RPC 2.0, one message per line) on stdin
// and stdout. Each tool runs the CLI command of the same name with --json,
// in this process, so a tool and its command answer the same way and
// can't drift apart. Proofstack's mcp works the same way.

// mcpProtocols are the protocol versions this server answers to.
var mcpProtocols = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// mcpParam is one tool argument and how it becomes a command-line argument.
type mcpParam struct {
	Name     string
	Type     string // string, boolean, integer or array (of strings)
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
	// After are arguments that go after everything else, like the -- that
	// starts exec's command.
	After string
}

var (
	pFile     = mcpParam{Name: "file", Type: "string", Flag: "file", About: "the stack file (default envstack.yaml, or ENVSTACK_FILE)"}
	pInstance = mcpParam{Name: "instance", Type: "string", Flag: "instance", About: "the instance (default main, or ENVSTACK_INSTANCE)"}
	pProfile  = mcpParam{Name: "profile", Type: "string", Flag: "profile", About: "a profile from the stack file"}
	pRequires = mcpParam{Name: "requires", Type: "string", Flag: "requires", About: "a plan's requires block: a YAML or JSON file"}
	pWait     = mcpParam{Name: "wait", Type: "string", Flag: "wait", About: "how long Compose may take to make the dependencies ready, like 5m"}
	pSeed     = mcpParam{Name: "seed", Type: "string", Flag: "seed", About: "the seed, so the same records come out again"}
	pNow      = mcpParam{Name: "now", Type: "string", Flag: "now", About: "the time now: and today: use (RFC 3339 or a date)"}
	pStore    = mcpParam{Name: "store", Type: "string", Required: true, About: "a store, as data_stores lists them"}
	pPoint    = mcpParam{Name: "name", Type: "string", Required: true, About: "the point's name, like after_login"}
	attached  = []mcpParam{pFile, pInstance}
)

// mcpTools lists every command. mcp itself is left out: it keeps running.
var mcpTools = []mcpTool{
	{Name: "guide", Command: []string{"guide"}, About: "The loop (up, check, fix, exec, down) and its rules in a few lines. Read it first."},
	{Name: "explain", Command: []string{"explain"}, About: "Everything envstack can do, by area, each with the command that does it and its MCP tool.",
		Params: []mcpParam{{Name: "topic", Type: "string", About: "keep only what matches, such as data or native"}}},
	{Name: "help", Command: []string{"help"}, About: "Every command and its flags."},
	{Name: "version", Command: []string{"version"}, About: "This build's version, commit and schema versions."},
	{Name: "schema", Command: []string{"schema"}, About: "Print a JSON Schema: the stack file's, the health report's or a factory or dataset file's.",
		Params: []mcpParam{{Name: "name", Type: "string", Enum: []string{"stack", "report", "factory", "dataset"}, About: "which schema (default stack)"}}},
	{Name: "doctor", Command: []string{"doctor"}, About: "Check this machine can run the stack and its plans: tools, the stack file, env vars and fixed ports. Exit 1 when something up needs is missing.",
		Params: []mcpParam{pFile}},
	{Name: "init", Command: []string{"init", "--hook=false"}, About: "Draft envstack.yaml from what the repo already has (with no compose file, the stack file defines its dependencies with presets), and list every guess and what it couldn't settle. Never overwrites without force. Adds the Claude Code session start hook to .claude/settings.json only when hook is true.",
		Params: []mcpParam{{Name: "dir", Type: "string", Flag: "dir", About: "the repo folder (default .)"},
			{Name: "hook", Type: "boolean", Flag: "hook", About: "also add the session start hook (envstack hook session-start) to the repo's .claude/settings.json"},
			{Name: "force", Type: "boolean", Flag: "force", About: "overwrite a stack file that is already there"},
			{Name: "dry_run", Type: "boolean", Flag: "dry-run", About: "print the drafts without writing them"},
			{Name: "evidence_style", Type: "string", Flag: "evidence-style", About: "the look of Proofstack's evidence pages (default, light, compact, or a .css file); ask the person which they want"}}},
	{Name: "lint", Command: []string{"lint"}, About: "Check the stack file: schema errors, unknown references, missing ready checks, dependencies with no healthcheck, parts no surface covers, secrets in values. Each with a fix. Exit 2 on errors.",
		Params: []mcpParam{pFile, {Name: "strict", Type: "boolean", Flag: "strict", About: "exit 2 on warnings too"}}},
	{Name: "up", Command: []string{"up"}, About: "Start the dependencies and services, check every part and surface, and return the health report. Exit 1 when anything is unhealthy.",
		Params: []mcpParam{pFile, {Name: "instance", Type: "string", Flag: "instance", About: "the instance, or auto to name it after the git worktree"},
			{Name: "ports", Type: "string", Flag: "ports", Enum: []string{"fixed", "auto"}, About: "auto gives every part a free port, so instances run side by side"},
			pWait, pProfile, pRequires,
			{Name: "dry_run", Type: "boolean", Flag: "dry-run", About: "check the files and return what up would start, starting nothing"}}},
	{Name: "plan", Command: []string{"plan"}, About: "The parts an environment needs, each with its mode and why, starting nothing.",
		Params: []mcpParam{pFile, pProfile, pRequires}},
	{Name: "profiles", Command: []string{"profiles"}, About: "The stack file's profiles and what each starts.", Params: []mcpParam{pFile}},
	{Name: "ensure", Command: []string{"ensure"}, About: "Make the instance match a plan's requires block: start what isn't up in that shape, load or reset the dataset, return the vars. Exit 1 with the health report.",
		Params: []mcpParam{pFile, pInstance, {Name: "requires", Type: "string", Flag: "requires", Required: true, About: "a plan's requires block: a YAML or JSON file, or the JSON itself"}, pWait}},
	{Name: "status", Command: []string{"status"}, About: "What is running for an instance, every other instance, and what to run next.", Params: attached},
	{Name: "health", Command: []string{"health"}, About: "Check every part and surface again, restarting nothing. Exit 1 when anything fails.", Params: attached},
	{Name: "restart", Command: []string{"restart"}, About: "Build and start one host service again, then check it and every surface.",
		Params: append([]mcpParam{{Name: "service", Type: "string", Required: true, About: "the service to restart"}}, attached...)},
	{Name: "logs", Command: []string{"logs"}, About: "One part's last log lines, container or host service.",
		Params: append([]mcpParam{{Name: "part", Type: "string", Required: true, About: "the part"},
			{Name: "tail", Type: "integer", Flag: "tail", About: "how many of the last lines (default 100)"}}, attached...)},
	{Name: "env", Command: []string{"env"}, About: "The healthy instance's outputs.",
		Params: append([]mcpParam{{Name: "format", Type: "string", Flag: "format", Enum: []string{"dotenv", "json", "shell"}, About: "default dotenv"}}, attached...)},
	{Name: "exec", Command: []string{"exec"}, After: "--", About: "Run a command with the outputs as PROOFSTACK_VAR_* and the pinned tools first on PATH; returns its exit code and output.",
		Params: append(append([]mcpParam{}, attached...), mcpParam{Name: "command", Type: "array", Required: true, About: "the command and its arguments, like [\"proofstack\", \"run\", \"tests\"]"})},
	{Name: "tools", Command: []string{"tools"}, About: "Fetch the stack file's pinned tools and list them.", Params: []mcpParam{pFile}},
	{Name: "down", Command: []string{"down"}, About: "Stop the services and the instance's Compose project.",
		Params: append([]mcpParam{{Name: "keep_data", Type: "boolean", Flag: "keep-data", About: "keep the volumes and the saved points"}}, attached...)},
	{Name: "reset", Command: []string{"reset"}, About: "Put every store back to the reset point, then check it all again.", Params: attached},
	{Name: "config_show", Command: []string{"config", "show"}, About: "The config file Envstack wrote for a service, or with diff what changed from the committed one.",
		Params: append([]mcpParam{{Name: "service", Type: "string", Required: true, About: "the service"},
			{Name: "diff", Type: "boolean", Flag: "diff", About: "also show what changed from the committed file"}}, attached...)},
	{Name: "data_snapshot", Command: []string{"data", "snapshot"}, About: "Save the stores as a named point.", Params: append([]mcpParam{pPoint}, attached...)},
	{Name: "data_restore", Command: []string{"data", "restore"}, About: "Put the stores back to a named point, then check it all.", Params: append([]mcpParam{pPoint}, attached...)},
	{Name: "data_stores", Command: []string{"data", "stores"}, About: "List the stores: Postgres tables, Redis, mocks, services.", Params: attached},
	{Name: "data_schema", Command: []string{"data", "schema"}, About: "One store's fields, keys, enums and references.", Params: append([]mcpParam{pStore}, attached...)},
	{Name: "data_insert", Command: []string{"data", "insert"}, About: "Write a JSON record (or a list) and return it as the store kept it. Exit 2 if refused.",
		Params: append([]mcpParam{pStore, {Name: "record", Type: "string", Required: true, About: "the record as JSON"}}, attached...)},
	{Name: "data_clear", Command: []string{"data", "clear"}, About: "Empty one store.", Params: append([]mcpParam{pStore}, attached...)},
	{Name: "data_factories", Command: []string{"data", "factories"}, About: "List the factories in envstack/factories.", Params: []mcpParam{pFile}},
	{Name: "data_make", Command: []string{"data", "make"}, About: "Make records from a factory, its refs and also records.",
		Params: append([]mcpParam{{Name: "factory", Type: "string", Required: true, About: "FACTORY or FACTORY:TRAIT,..."},
			{Name: "set", Type: "array", Flag: "set", About: "FIELD=VALUE overrides"},
			{Name: "count", Type: "integer", Flag: "count", About: "how many (default 1)"},
			{Name: "as", Type: "string", Flag: "as", About: "keep the record as NAME for ${NAME.FIELD}"}, pSeed, pNow}, attached...)},
	{Name: "data_datasets", Command: []string{"data", "datasets"}, About: "List the datasets in envstack/datasets.", Params: []mcpParam{pFile}},
	{Name: "data_load", Command: []string{"data", "load"}, About: "Go back to the data up started with, load a dataset, save it as the reset point and add its outputs to the vars.",
		Params: append([]mcpParam{{Name: "name", Type: "string", Required: true, About: "the dataset"}, pSeed, pNow}, attached...)},
	{Name: "data_infer", Command: []string{"data", "infer"}, About: "Draft a factory per table, topic and POST operation into envstack/factories, listing every guess.",
		Params: append([]mcpParam{{Name: "force", Type: "boolean", Flag: "force", About: "overwrite factories already there"}}, attached...)},
	{Name: "data_lint", Command: []string{"data", "lint"}, About: "Check every factory against the live schemas.", Params: attached},
}

// args turns a tool's arguments into the command's arguments.
func (t mcpTool) args(in map[string]any) ([]string, error) {
	known := map[string]bool{}
	var flags, pos, after []string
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
		case "integer":
			n, ok := v.(float64)
			if !ok || n != math.Trunc(n) {
				return nil, fmt.Errorf("%s must be a whole number", p.Name)
			}
			vals = []string{strconv.FormatInt(int64(n), 10)}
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
		if t.After != "" && p.Type == "array" && p.Flag == "" {
			after = append(after, vals...) // the command after --: passed as is
			continue
		}
		for _, s := range vals {
			if p.Flag != "" {
				flags = append(flags, "-"+p.Flag+"="+s)
				continue
			}
			if strings.HasPrefix(s, "-") {
				return nil, fmt.Errorf("%s %q can't start with -", p.Name, s)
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
	out = append(append(out, pos...), flags...)
	if t.After != "" {
		out = append(append(out, t.After), after...)
	}
	return out, nil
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
	pos, err := a.flags(newFlags("mcp"), args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("run envstack mcp with no arguments", "mcp doesn't take %q", pos[0])
	}
	if a.json {
		return badInput("run envstack mcp without --json; it speaks MCP on stdin and stdout", "mcp takes no --json")
	}
	if a.live != nil {
		a.live.Stop(true)
	}
	// Commands run inside the server must not read the protocol stream.
	stdin = strings.NewReader("")
	return serveMCP(os.Stdin, a.out, a.log)
}

// serveMCP answers MCP requests from in until it closes: one JSON-RPC
// message (or a batch array) per line, with no limit on a line's length.
func serveMCP(in io.Reader, out, log io.Writer) error {
	r := bufio.NewReader(in)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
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
		for _, known := range mcpProtocols {
			if known == p.ProtocolVersion {
				v = known
			}
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "envstack", "version": buildVersion()},
			"instructions":    "Call the guide tool first: it explains the loop (up, check, fix, exec, down) in a few lines.",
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
// (unhealthy, or doctor found something missing) is an answer, not an
// error; exit 2 and 3 are errors the agent fixes.
func callTool(t mcpTool, in map[string]any, log io.Writer) map[string]any {
	args, err := t.args(in)
	if err != nil {
		doc, _ := json.Marshal(map[string]any{"error": cliError{Code: exitBadInput, Message: err.Error(),
			Fix: "call tools/list to see this tool's arguments"}})
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(doc)}}, "isError": true}
	}
	var stdout, stderr bytes.Buffer
	if t.Name == "exec" {
		// The command's own stderr and exit code are part of the answer.
		log = &stderr
	}
	code := cli(args, &stdout, log)
	content := []any{map[string]any{"type": "text", "text": strings.TrimSpace(stdout.String())}}
	if t.Name == "exec" {
		if s := strings.TrimSpace(stderr.String()); s != "" {
			content = append(content, map[string]any{"type": "text", "text": "stderr:\n" + s})
		}
		content = append(content, map[string]any{"type": "text", "text": fmt.Sprintf("exit %d", code)})
		return map[string]any{"content": content, "isError": code != 0}
	}
	if code == exitUnhealthy {
		content = append(content, map[string]any{"type": "text", "text": "exit 1: something is unhealthy or missing (see above)"})
	}
	return map[string]any{"content": content, "isError": code >= exitBadInput}
}

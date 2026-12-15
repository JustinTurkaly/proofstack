package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/internal/explain"
)

// HONEY-244: explain lists every command dispatch handles and every MCP
// tool, and each capability's usage names flags its command has.
func TestExplainListsEveryCommand(t *testing.T) {
	listed := map[string]bool{}
	first := map[string]bool{}
	for _, ar := range capabilities {
		if ar.Area == "" || ar.About == "" || len(ar.Capabilities) == 0 {
			t.Errorf("area %q needs a name, an about and capabilities", ar.Area)
		}
		for _, c := range ar.Capabilities {
			listed[c.Command] = true
			first[strings.Fields(c.Command)[0]] = true
			if c.About == "" || !strings.HasPrefix(c.Usage, "proofstack "+c.Command) {
				t.Errorf("%q: needs an about and a usage starting with proofstack %s", c.Usage, c.Command)
			}
		}
	}
	cmds, err := explain.Dispatched("main.go", "dispatch")
	if err != nil {
		t.Fatal(err)
	}
	dispatched := map[string]bool{}
	hidden := map[string]bool{"-h": true, "--help": true, "--version": true}
	for _, c := range cmds {
		dispatched[c] = true
		if !hidden[c] && !first[c] {
			t.Errorf("proofstack %s is not in explain's list: add it to capabilities in explain.go", c)
		}
	}
	for c := range first {
		if !dispatched[c] {
			t.Errorf("explain lists proofstack %s, which isn't a command", c)
		}
	}
	for _, tl := range mcpTools {
		if !listed[strings.Join(tl.Command, " ")] {
			t.Errorf("MCP tool %s (proofstack %s) is not in explain's list", tl.Name, strings.Join(tl.Command, " "))
		}
	}
	// Each flag a usage line names is one its command takes.
	for _, ar := range capabilities {
		for _, c := range ar.Capabilities {
			flags := explain.Flags(c.Usage)
			if len(flags) == 0 {
				continue
			}
			_, help, _ := call(append(explain.Words(c.Usage), "--help")...)
			if !strings.HasPrefix(help, "flags for proofstack") {
				t.Errorf("%q: no --help for its command", c.Usage)
				continue
			}
			for _, f := range flags {
				if !regexp.MustCompile(`(?m)^\s+-` + regexp.QuoteMeta(f) + `(\s|$)`).MatchString(help) {
					t.Errorf("%q: proofstack %s has no -%s flag", c.Usage, c.Command, f)
				}
			}
		}
	}
}

func TestExplain(t *testing.T) {
	code, out, _ := call("explain")
	if code != 0 || !strings.Contains(out, "\nRunning and evidence: ") || !strings.Contains(out, "  proofstack mutate --src") || !strings.Contains(out, "envstack explain") {
		t.Errorf("explain: exit %d\n%s", code, out)
	}
	code, out, _ = call("explain", "--json")
	var d explain.Doc
	if err := json.Unmarshal([]byte(out), &d); err != nil || code != 0 {
		t.Fatalf("explain --json: exit %d, %v\n%s", code, err, out)
	}
	if d.Tool != "proofstack" || d.Count != explain.Count(capabilities) || len(d.Areas) != len(capabilities) || d.Topic != "" {
		t.Errorf("explain --json: %+v", d)
	}
	tools := 0
	for _, ar := range d.Areas {
		for _, c := range ar.Capabilities {
			if c.Command == "lock check" && c.MCPTool != "lock_check" {
				t.Errorf("lock check's MCP tool is %q", c.MCPTool)
			}
			if c.MCPTool != "" {
				tools++
			}
		}
	}
	if tools == 0 {
		t.Error("no capability names its MCP tool")
	}

	code, out, _ = call("explain", "replay", "--json")
	d = explain.Doc{}
	json.Unmarshal([]byte(out), &d)
	if code != 0 || d.Topic != "replay" || d.Count == 0 || d.Count >= explain.Count(capabilities) {
		t.Errorf("explain replay: exit %d, %d of %d\n%s", code, d.Count, explain.Count(capabilities), out)
	}
	for _, ar := range d.Areas {
		for _, c := range ar.Capabilities {
			if !strings.Contains(strings.ToLower(ar.Area+ar.About+c.Usage+c.About), "replay") {
				t.Errorf("explain replay kept %q", c.Usage)
			}
		}
	}

	code, out, _ = call("explain", "zzz", "--json")
	if code != 2 || !strings.Contains(out, `"fix": "run proofstack explain with no topic`) {
		t.Errorf("explain zzz: exit %d\n%s", code, out)
	}
}

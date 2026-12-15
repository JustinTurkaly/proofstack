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
			if c.About == "" || !strings.HasPrefix(c.Usage, "envstack "+c.Command) {
				t.Errorf("%q: needs an about and a usage starting with envstack %s", c.Usage, c.Command)
			}
		}
	}
	cmds, err := explain.Dispatched("main.go", "dispatch")
	if err != nil {
		t.Fatal(err)
	}
	dispatched := map[string]bool{}
	hidden := map[string]bool{"-h": true, "--help": true, "--version": true, "__stub": true}
	for _, c := range cmds {
		dispatched[c] = true
		if !hidden[c] && !first[c] {
			t.Errorf("envstack %s is not in explain's list: add it to capabilities in explain.go", c)
		}
	}
	for c := range first {
		if !dispatched[c] {
			t.Errorf("explain lists envstack %s, which isn't a command", c)
		}
	}
	for _, tl := range mcpTools {
		var words []string
		for _, w := range tl.Command {
			if !strings.HasPrefix(w, "-") {
				words = append(words, w)
			}
		}
		if !listed[strings.Join(words, " ")] {
			t.Errorf("MCP tool %s (envstack %s) is not in explain's list", tl.Name, strings.Join(tl.Command, " "))
		}
	}
	for _, ar := range capabilities {
		for _, c := range ar.Capabilities {
			flags := explain.Flags(c.Usage)
			if len(flags) == 0 {
				continue
			}
			words := explain.Words(c.Usage)
			// Commands such as data make read some flags of their own, so
			// their help line counts too.
			help := commandHelp(words) + usage(words)
			if help == "" {
				t.Errorf("%q: no --help or help line for its command", c.Usage)
				continue
			}
			for _, f := range flags {
				if !regexp.MustCompile(`(^|[\s\[|])-?-` + regexp.QuoteMeta(f) + `([\s=\]|]|$)`).MatchString(help) {
					t.Errorf("%q: envstack %s has no -%s flag", c.Usage, c.Command, f)
				}
			}
		}
	}
}

func TestExplain(t *testing.T) {
	code, out, _ := run("explain")
	if code != 0 || !strings.Contains(out, "\nData: ") || !strings.Contains(out, "  envstack up --driver auto|docker|native") || !strings.Contains(out, "proofstack explain") {
		t.Errorf("explain: exit %d\n%s", code, out)
	}
	code, out, _ = run("explain", "--json")
	var d explain.Doc
	if err := json.Unmarshal([]byte(out), &d); err != nil || code != 0 {
		t.Fatalf("explain --json: exit %d, %v\n%s", code, err, out)
	}
	if d.Tool != "envstack" || d.Count != explain.Count(capabilities) || len(d.Areas) != len(capabilities) {
		t.Errorf("explain --json: %+v", d)
	}
	for _, ar := range d.Areas {
		for _, c := range ar.Capabilities {
			if c.Command == "data load" && c.MCPTool != "data_load" {
				t.Errorf("data load's MCP tool is %q", c.MCPTool)
			}
		}
	}
	code, out, _ = run("explain", "data", "--json")
	d = explain.Doc{}
	json.Unmarshal([]byte(out), &d)
	if code != 0 || d.Topic != "data" || d.Count == 0 || d.Count >= explain.Count(capabilities) {
		t.Errorf("explain data: exit %d, %d of %d\n%s", code, d.Count, explain.Count(capabilities), out)
	}
	code, out, _ = run("explain", "zzz", "--json")
	if code != 2 || !strings.Contains(out, `"fix": "run envstack explain with no topic`) {
		t.Errorf("explain zzz: exit %d\n%s", code, out)
	}
}

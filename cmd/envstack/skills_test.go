package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Claude Code plugin's stack-* skills run only envstack commands, and only
// ones that exist with the flags they use (HONEY-203). The proofstack skills
// are checked the same way in cmd/proofstack.
func TestPluginStackSkills(t *testing.T) {
	root := filepath.Join("..", "..", "agents", "claude-code", "skills")
	skills, _ := filepath.Glob(filepath.Join(root, "stack-*", "SKILL.md"))
	have := map[string]bool{}
	for _, s := range skills {
		have[filepath.Base(filepath.Dir(s))] = true
	}
	for _, want := range []string{"stack-up", "stack-debug", "stack-data", "stack-onboard"} {
		if !have[want] {
			t.Errorf("the plugin has no %s skill (got %v)", want, skills)
		}
	}
	front := regexp.MustCompile(`(?s)\A---\nname: ([a-z-]+)\ndescription: ([^\n]+)\n(?:[a-z-]+: [^\n]+\n)*---\n`)
	// Every fenced block, whatever its tag, is a command list.
	block := regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	// Inline code that starts like a command must be an envstack command.
	inline := regexp.MustCompile("`((?:proofstack|docker|go|git|gh|curl|make|npm|psql|redis-cli|kubectl|rm|sudo|bash|sh) [^`]*)`")
	meta := regexp.MustCompile("[|;&<>`]|\\$\\(")
	placeholder := regexp.MustCompile(`<[a-z-]+>`) // <service>, not a redirect
	for _, s := range skills {
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		m := front.FindSubmatch(b)
		if m == nil || string(m[1]) != filepath.Base(filepath.Dir(s)) {
			t.Errorf("%s: frontmatter needs name (the folder's name) and description", s)
		}
		if m != nil && !strings.Contains(string(m[0]), "allowed-tools: Bash(envstack:*)") {
			t.Errorf("%s: allowed-tools should start with Bash(envstack:*)", s)
		}
		for _, m := range inline.FindAllSubmatch(b, -1) {
			t.Errorf("%s tells the agent to run something other than envstack: %q", s, m[1])
		}
		blocks := block.FindAllSubmatch(b, -1)
		if len(blocks) == 0 {
			t.Errorf("%s has no sh blocks", s)
		}
		for _, bl := range blocks {
			for _, line := range strings.Split(strings.TrimSpace(string(bl[1])), "\n") {
				line = strings.TrimSpace(line)
				fields := strings.Fields(line)
				if meta.MatchString(placeholder.ReplaceAllString(line, "x")) {
					t.Errorf("%s chains, pipes or redirects a command: %q", s, line)
					continue
				}
				if len(fields) < 2 || fields[0] != "envstack" {
					t.Errorf("%s runs something other than envstack: %q", s, line)
					continue
				}
				cmd := []string{fields[1]}
				if (fields[1] == "data" || fields[1] == "config" || fields[1] == "compose") && len(fields) > 2 {
					cmd = append(cmd, fields[2])
				}
				help := commandHelp(cmd)
				if help == "" {
					t.Errorf("%s: %q is not a command", s, "envstack "+strings.Join(cmd, " "))
					continue
				}
				for _, f := range fields[len(cmd)+1:] {
					if f == "--" {
						break
					}
					name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
					if !strings.HasPrefix(f, "-") || name == "json" {
						continue
					}
					if !regexp.MustCompile(`(?m)^\s+-`+regexp.QuoteMeta(name)+`(\s|$)`).MatchString(help) &&
						!regexp.MustCompile(`(^|[\s\[|])--`+regexp.QuoteMeta(name)+`([\s\]=|]|$)`).MatchString(usage(cmd)) {
						t.Errorf("%s: envstack %s has no %s flag", s, strings.Join(cmd, " "), f)
					}
				}
			}
		}
	}
}

// commandHelp returns a command's flag help, or "" when it isn't a command.
// Commands that need an argument before they print help get a placeholder.
func commandHelp(cmd []string) string {
	for _, args := range [][]string{cmd, append(append([]string{}, cmd...), "x")} {
		_, out, errOut := run(append(append([]string{}, args...), "--help")...)
		help := out + errOut
		if strings.HasPrefix(help, "flags for envstack "+strings.Join(cmd, " ")+":") {
			return help
		}
	}
	return ""
}

// usage returns a command's lines in envstack help, for commands such as
// data make that read their own flags.
func usage(cmd []string) string {
	_, out, _ := run("help")
	start := strings.Index(out, "  envstack "+strings.Join(cmd, " ")+" ")
	if start < 0 {
		return ""
	}
	rest := out[start+2:]
	if end := strings.Index(rest, "\n  envstack "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

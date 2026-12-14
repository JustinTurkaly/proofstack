package findings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Marker opens the PR comment, so a later review updates the same comment.
const Marker = "<!-- proofstack-review -->"

// Markdown is the PR comment for a report: each kept finding with its
// repro, then the dropped ones folded away.
func Markdown(r *Report) string {
	var b strings.Builder
	b.WriteString(Marker + "\n### Proven-only review\n\n")
	switch n := len(r.Kept); n {
	case 0:
		b.WriteString("No finding reproduced, so the review passes.\n")
	case 1:
		b.WriteString("1 finding reproduces, so this PR doesn't merge until it's fixed.\n")
	default:
		fmt.Fprintf(&b, "%d findings reproduce, so this PR doesn't merge until they're fixed.\n", n)
	}
	for _, k := range r.Kept {
		fmt.Fprintf(&b, "\n#### %s %s\n\n", strings.Join(k.IDs, ", "), k.Title)
		var facts []string
		if len(k.Reviewers) > 0 {
			facts = append(facts, "Found by "+strings.Join(k.Reviewers, " and ")+".")
		}
		if k.RootCause != "" {
			facts = append(facts, "Root cause: "+k.RootCause+".")
		}
		if len(facts) > 0 {
			b.WriteString(strings.Join(facts, " ") + "\n\n")
		}
		for _, rp := range k.Repros {
			fence := fenceFor(rp.Command, rp.Output)
			fmt.Fprintf(&b, "%ssh\n$ %s\n%s%s\n", fence, rp.Command, withNewline(rp.Output), fence)
			fmt.Fprintf(&b, "Breaks: %s.\n\n", strings.Join(rp.Broken, "; "))
		}
		// A gap in the spec merged under a bug keeps its proposal too.
		if k.EARS != "" {
			fmt.Fprintf(&b, "Proposed requirement:\n\n> %s\n\n", k.EARS)
			if len(k.PlanStep) > 0 {
				var pretty bytes.Buffer
				_ = indent(&pretty, k.PlanStep)
				fmt.Fprintf(&b, "Proposed plan step:\n\n```json\n%s\n```\n", pretty.String())
			}
		}
	}
	if len(r.Dropped) > 0 {
		fmt.Fprintf(&b, "\n<details><summary>%s left out</summary>\n\n", count(len(r.Dropped), "finding"))
		for _, d := range r.Dropped {
			fmt.Fprintf(&b, "- **%s** %s: %s\n", d.ID, d.Title, d.Reason)
		}
		b.WriteString("\n</details>\n")
	}
	return b.String()
}

// fenceFor gives a code fence longer than any run of backticks in the
// text, so a command or its output can't close the block early.
func fenceFor(texts ...string) string {
	longest := 0
	for _, t := range texts {
		run := 0
		for _, c := range t {
			if c == '`' {
				run++
				if run > longest {
					longest = run
				}
			} else {
				run = 0
			}
		}
	}
	if longest < 3 {
		return "```"
	}
	return strings.Repeat("`", longest+1)
}

func withNewline(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func indent(dst *bytes.Buffer, raw []byte) error {
	if err := json.Indent(dst, raw, "", "  "); err != nil {
		dst.Reset()
		dst.Write(raw)
		return err
	}
	return nil
}

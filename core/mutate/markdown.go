package mutate

import (
	"fmt"
	"strings"
)

// Marker opens the PR comment, so a later run updates the same comment.
const Marker = "<!-- proofstack-mutation -->"

// Markdown is the PR comment for a result: how strongly each requirement
// is proven, and the changes no linked test caught.
func Markdown(r *Result) string {
	var b strings.Builder
	b.WriteString(Marker + "\n### Mutation testing\n\n")
	weak := r.Weak()
	switch len(weak) {
	case 0:
		fmt.Fprintf(&b, "A linked test caught at least one of the %s made to each requirement's code.\n", count(len(r.Mutants), "change"))
	case 1:
		fmt.Fprintf(&b, "%s is only weakly proven: its tests pass, and they still pass with its code broken.\n", weak[0])
	default:
		fmt.Fprintf(&b, "%s are only weakly proven: their tests pass, and they still pass with their code broken.\n", strings.Join(weak, ", "))
	}
	b.WriteString("\n| Requirement | Proof | Changes caught |\n|---|---|---|\n")
	for _, q := range r.Requirements {
		fmt.Fprintf(&b, "| %s | %s | %d of %d |\n", q.ID, q.Strength, q.Killed, q.Mutants)
	}
	var lines []string
	for _, q := range r.Requirements {
		for _, id := range q.Survived {
			if m := r.Mutant(id); m != nil {
				lines = append(lines, fmt.Sprintf("- %s: `%s` line %d, `%s` to `%s`", q.ID, m.File, m.Line, m.From, m.To))
			}
		}
	}
	if len(lines) > 0 {
		fmt.Fprintf(&b, "\n<details><summary>%s no linked test caught</summary>\n\n%s\n\n</details>\n", count(len(lines), "change"), strings.Join(lines, "\n"))
	}
	for _, u := range r.Unknown {
		fmt.Fprintf(&b, "\nNot tried: %s.\n", u)
	}
	return b.String()
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

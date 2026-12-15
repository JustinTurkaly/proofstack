// Package mutate is mutation testing for a plan's requirements
// (HONEY-240): small deliberate changes to the code a requirement covers,
// with its linked tests run again after each one. A requirement whose
// tests never fail on any change is only weakly proven: the tests pass,
// but they would pass with the code broken too.
package mutate

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Schema is the version string every mutation result carries.
const Schema = "proofstack.mutation/v1"

// Strengths of a requirement's proof.
const (
	Strong   = "strong"   // a linked test failed on every change
	Partial  = "partial"  // a linked test failed on some changes, not all
	Weak     = "weak"     // no linked test failed on any change
	Untested = "untested" // no change could be made to its code
)

// Result is one mutation run of a test folder.
type Result struct {
	Schema string `json:"schema"`
	// Status is "weak" when any requirement is only weakly proven, else
	// "strong".
	Status       string        `json:"status"`
	Files        []string      `json:"files"`
	Mutants      []Mutant      `json:"mutants"`
	Requirements []Requirement `json:"requirements"`
	// Unknown says what wasn't tried, in words.
	Unknown []string `json:"unknown,omitempty"`
}

// Mutant is one deliberate change to one line.
type Mutant struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Line int    `json:"line"`
	// From and To are the text that was swapped.
	From string `json:"from"`
	To   string `json:"to"`
	// Requirements are the requirements whose code the file is.
	Requirements []string `json:"requirements"`
	// Killed says a test failed with the change in place. KilledBy are the
	// steps that failed; a run that timed out kills the mutant with none.
	Killed   bool     `json:"killed"`
	KilledBy []string `json:"killed_by,omitempty"`
	TimedOut bool     `json:"timed_out,omitempty"`
	// Broke says the tests could not run at all with the change in place.
	Broke bool `json:"broke,omitempty"`
}

// Requirement is how strongly a requirement's linked tests prove it.
type Requirement struct {
	ID       string `json:"id"`
	Strength string `json:"strength"`
	Mutants  int    `json:"mutants"`
	Killed   int    `json:"killed"`
	// Survived are the mutants none of its linked tests caught.
	Survived []string `json:"survived,omitempty"`
}

// Change is one possible mutation in a file: line Line (from 1), bytes
// [Start, End) of the whole file swapped for To.
type Change struct {
	Line       int
	Start, End int
	From, To   string
}

// Apply returns src with c made.
func (c Change) Apply(src []byte) []byte {
	out := make([]byte, 0, len(src)+len(c.To))
	out = append(out, src[:c.Start]...)
	out = append(out, c.To...)
	return append(out, src[c.End:]...)
}

// swaps are the operator changes, longest first so "<=" is never read as
// "<". Each is a likely slip: a flipped comparison, the wrong boundary,
// the other arithmetic or logic operator.
var swaps = []struct{ from, to string }{
	{"==", "!="}, {"!=", "=="}, {"<=", "<"}, {">=", ">"},
	{"&&", "||"}, {"||", "&&"},
	{"<", "<="}, {">", ">="}, {"+", "-"}, {"-", "+"}, {"*", "/"}, {"/", "*"},
}

// words are the keyword changes, matched as whole words.
var words = map[string]string{
	"true": "false", "false": "true", "True": "False", "False": "True",
	"and": "or", "or": "and",
}

const opChars = "=<>!&|+-*/%^~:."

// syntax is how comments and long strings are written in a file's language.
type syntax struct {
	hash   bool // # starts a comment
	slash  bool // // and /* */ are comments
	triple bool // """ and ''' strings run over lines
}

func syntaxFor(name string) syntax {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".py", ".pyi":
		return syntax{hash: true, triple: true}
	case ".rb", ".sh", ".bash", ".pl", ".r", ".ex", ".exs", ".yaml", ".yml", ".toml":
		return syntax{hash: true}
	case ".php":
		return syntax{hash: true, slash: true}
	}
	return syntax{slash: true}
}

// Changes finds every mutation it can make in src, in order; name is the
// file's name, for its comment syntax. It skips comments and text inside
// quotes (Python docstrings and block comments included), operators that
// are part of a longer one (such as "->", "+=" or "**"), and numbers in
// decimals.
func Changes(name string, src []byte) []Change {
	syn := syntaxFor(name)
	var out []Change
	line := 1
	block := "" // the text that ends the string or comment we're in
	text := string(src)
	lineStart := true
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\n' {
			line++
			lineStart = true
			if block == `"` || block == "'" {
				block = "" // an unclosed one-line string ends with its line
			}
			continue
		}
		if block != "" {
			if c == '\\' && block != "*/" {
				i++
			} else if strings.HasPrefix(text[i:], block) {
				i += len(block) - 1
				block = ""
			}
			continue
		}
		if lineStart {
			lineStart = false
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				end = len(text) - i
			}
			if skipLine(strings.TrimSpace(text[i:i+end]), syn) {
				i += end - 1
				continue
			}
		}
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			continue
		case syn.triple && (strings.HasPrefix(text[i:], `"""`) || strings.HasPrefix(text[i:], "'''")):
			block = text[i : i+3]
			i += 2
			continue
		case syn.slash && strings.HasPrefix(text[i:], "/*"):
			block = "*/"
			i++
			continue
		case syn.slash && strings.HasPrefix(text[i:], "//"), syn.hash && c == '#':
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		case c == '"' || c == '\'' || c == '`':
			block = string(c)
			continue
		}
		if strings.IndexByte(opChars, c) >= 0 {
			j := i
			for j < len(text) && strings.IndexByte(opChars, text[j]) >= 0 {
				j++
			}
			tok := text[i:j]
			for _, s := range swaps {
				if tok == s.from {
					out = append(out, Change{Line: line, Start: i, End: j, From: s.from, To: s.to})
					break
				}
			}
			i = j - 1
			continue
		}
		if isWordStart(c) && (i == 0 || !isWord(text[i-1])) {
			j := i
			for j < len(text) && isWord(text[j]) {
				j++
			}
			if to, ok := words[text[i:j]]; ok {
				out = append(out, Change{Line: line, Start: i, End: j, From: text[i:j], To: to})
			}
			i = j - 1
			continue
		}
		if c >= '0' && c <= '9' && (i == 0 || !isWord(text[i-1]) && text[i-1] != '.') {
			j := i
			for j < len(text) && text[j] >= '0' && text[j] <= '9' {
				j++
			}
			if (j == len(text) || !isWord(text[j]) && text[j] != '.') && j-i < 10 {
				var n int
				fmt.Sscan(text[i:j], &n)
				out = append(out, Change{Line: line, Start: i, End: j, From: text[i:j], To: fmt.Sprint(n + 1)})
			}
			i = j - 1
		}
	}
	return out
}

// skipLine says a whole line has nothing to change: an import, or a
// comment the scanner wouldn't otherwise see.
func skipLine(line string, syn syntax) bool {
	for _, p := range []string{"import ", "from ", "package ", "--"} {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return strings.HasPrefix(line, "#") || syn.slash && strings.HasPrefix(line, "* ")
}

func isWordStart(c byte) bool { return c == '_' || unicode.IsLetter(rune(c)) }
func isWord(c byte) bool      { return isWordStart(c) || c >= '0' && c <= '9' }

// Sample keeps at most max changes, spread evenly through the file.
func Sample(cs []Change, max int) []Change {
	if max <= 0 || len(cs) <= max {
		return cs
	}
	out := make([]Change, 0, max)
	for k := 0; k < max; k++ {
		out = append(out, cs[k*len(cs)/max])
	}
	return out
}

// Score fills in the requirements and the status from the mutants.
// reqs are every requirement linked to a file; covers maps a step id to
// the requirements its test covers.
func (r *Result) Score(reqs []string, covers map[string][]string) {
	r.Requirements = nil
	for _, id := range reqs {
		q := Requirement{ID: id}
		for _, m := range r.Mutants {
			if !contains(m.Requirements, id) {
				continue
			}
			q.Mutants++
			caught := m.TimedOut || m.Broke
			for _, st := range m.KilledBy {
				if contains(covers[st], id) {
					caught = true
				}
			}
			if caught {
				q.Killed++
			} else {
				q.Survived = append(q.Survived, m.ID)
			}
		}
		switch {
		case q.Mutants == 0:
			q.Strength = Untested
		case q.Killed == 0:
			q.Strength = Weak
		case q.Killed < q.Mutants:
			q.Strength = Partial
		default:
			q.Strength = Strong
		}
		r.Requirements = append(r.Requirements, q)
	}
	sort.Slice(r.Requirements, func(i, j int) bool { return idLess(r.Requirements[i].ID, r.Requirements[j].ID) })
	r.Status = Strong
	for _, q := range r.Requirements {
		if q.Strength == Weak {
			r.Status = Weak
		}
	}
}

// Weak lists the requirements that are only weakly proven.
func (r *Result) Weak() []string {
	var out []string
	for _, q := range r.Requirements {
		if q.Strength == Weak {
			out = append(out, q.ID)
		}
	}
	return out
}

// Mutant returns the mutant with that id.
func (r *Result) Mutant(id string) *Mutant {
	for i := range r.Mutants {
		if r.Mutants[i].ID == id {
			return &r.Mutants[i]
		}
	}
	return nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// idLess sorts REQ-2 before REQ-10.
func idLess(a, b string) bool {
	pa, na := splitNum(a)
	pb, nb := splitNum(b)
	if pa != pb {
		return pa < pb
	}
	if na != nb {
		return na < nb
	}
	return a < b
}

func splitNum(s string) (string, int) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	n := 0
	fmt.Sscan(s[i:], &n)
	return s[:i], n
}

// Describe says what a mutant changed, for people.
func (m Mutant) Describe() string {
	return fmt.Sprintf("%s line %d: %s to %s", m.File, m.Line, m.From, m.To)
}

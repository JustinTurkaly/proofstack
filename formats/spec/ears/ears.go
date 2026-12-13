// Package ears reads and writes requirements written in EARS (the Easy
// Approach to Requirements Syntax) as markdown.
//
// The file is plain markdown. A bullet under a "Requirements" heading is a
// requirement; elsewhere, a bullet that starts with a bold id or says
// "shall" is one too. An optional "Scenarios" section holds examples:
//
//	# Title
//
//	## Requirements
//
//	- **REQ-1** When a sync is requested, the API shall queue a job.
//
//	## Scenarios
//
//	### SC-1 Happy path
//
//	Covers: REQ-1
//
//	- Given an advertiser exists
//	- When I request a sync
//	- Then a job is queued
package ears

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/spec"
)

// Format is the EARS markdown front end.
type Format struct{}

var _ spec.Format = Format{}

// Name is the format's name on the command line.
func (Format) Name() string { return "ears" }

// Detect claims markdown files that contain at least one "shall".
func (Format) Detect(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".md" && ext != ".markdown" {
		return false
	}
	b, err := os.ReadFile(path)
	return err == nil && shallRe.Match(b)
}

// Read parses one or more EARS markdown files into one document.
func (f Format) Read(paths []string) (*spec.Doc, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no files to read")
	}
	var out *spec.Doc
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		d := Parse(b, p)
		if out == nil {
			out = d
			continue
		}
		out.Requirements = append(out.Requirements, d.Requirements...)
		out.Scenarios = append(out.Scenarios, d.Scenarios...)
		out.Issues = append(out.Issues, d.Issues...)
	}
	if len(paths) > 1 {
		out.Source.Path = ""
	}
	return out, nil
}

var (
	shallRe    = regexp.MustCompile(`(?i)\bshall\b`)
	bulletRe   = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(.*)$`)
	idRe       = regexp.MustCompile(`^\*\*([A-Za-z][A-Za-z0-9_.-]*)\*\*:?\s*(.*)$`)
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	scenarioRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*-\d+[A-Za-z0-9_.-]*):?\s+(.*)$`)
	coversRe   = regexp.MustCompile(`(?i)^covers:\s*(.*)$`)
	reqNumRe   = regexp.MustCompile(`^REQ-(\d+)$`)
)

// Parse reads one EARS markdown file. It never fails: anything it can't
// understand becomes an issue on the document, with its line and a fix.
func Parse(b []byte, path string) *spec.Doc {
	d := &spec.Doc{Schema: spec.Schema, Source: spec.Source{Format: "ears", Path: path}}
	section := ""          // "requirements", "scenarios" or ""
	var sc *spec.Scenario  // scenario being read
	var lastStep *[]string // given, when or then list for "And"/"But"
	var missing []int      // indexes of requirements that had no id
	lines := splitLines(b)
	for i := 0; i < len(lines); i++ {
		n, line := i+1, lines[i]
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
			}
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			level, text := len(m[1]), m[2]
			switch {
			case level == 1 && d.Title == "":
				d.Title = text
			case strings.Contains(strings.ToLower(text), "requirement"):
				section, sc = "requirements", nil
			case strings.Contains(strings.ToLower(text), "scenario") && level <= 2:
				section, sc = "scenarios", nil
			case section == "scenarios" && level >= 3:
				id, title := "", text
				if m := scenarioRe.FindStringSubmatch(text); m != nil {
					id, title = m[1], m[2]
				}
				if id == "" {
					id = fmt.Sprintf("SC-%d", len(d.Scenarios)+1)
					d.Issues = append(d.Issues, spec.Issue{Line: n, ID: id, Message: "scenario has no id",
						Fix: fmt.Sprintf("start the heading with an id, like \"### %s %s\"", id, text)})
				}
				d.Scenarios = append(d.Scenarios, spec.Scenario{ID: id, Title: title, Line: n})
				sc, lastStep = &d.Scenarios[len(d.Scenarios)-1], nil
			case level <= 2:
				section, sc = "", nil
			}
			continue
		}
		if sc != nil {
			if m := coversRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
				for _, c := range strings.Split(m[1], ",") {
					if c = strings.TrimSpace(c); c != "" {
						sc.Covers = append(sc.Covers, c)
					}
				}
				continue
			}
			if m := bulletRe.FindStringSubmatch(line); m != nil {
				kw, rest, _ := strings.Cut(m[1], " ")
				switch strings.ToLower(kw) {
				case "given":
					sc.Given, lastStep = append(sc.Given, rest), &sc.Given
				case "when":
					sc.When, lastStep = append(sc.When, rest), &sc.When
				case "then":
					sc.Then, lastStep = append(sc.Then, rest), &sc.Then
				case "and", "but":
					if lastStep != nil {
						*lastStep = append(*lastStep, rest)
					}
				}
			}
			continue
		}
		m := bulletRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text := m[1]
		// Continuation lines are indented under the bullet.
		for i+1 < len(lines) && isContinuation(lines[i+1]) {
			i++
			text += " " + strings.TrimSpace(lines[i])
		}
		id := ""
		if im := idRe.FindStringSubmatch(text); im != nil {
			id, text = im[1], im[2]
		}
		if section != "requirements" && id == "" && !shallRe.MatchString(text) {
			continue
		}
		r := spec.Requirement{ID: id, Text: strings.TrimSpace(text), Line: n}
		pattern, parts, problem := Classify(r.Text)
		r.Pattern, r.Parts = pattern, parts
		d.Requirements = append(d.Requirements, r)
		if id == "" {
			missing = append(missing, len(d.Requirements)-1)
		}
		if problem != nil {
			problem.Line, problem.ID = n, id
			d.Issues = append(d.Issues, *problem)
		}
	}
	// Give requirements without an id the next free REQ-n.
	next := 1
	for _, r := range d.Requirements {
		if m := reqNumRe.FindStringSubmatch(r.ID); m != nil {
			if k, _ := strconv.Atoi(m[1]); k >= next {
				next = k + 1
			}
		}
	}
	for _, idx := range missing {
		r := &d.Requirements[idx]
		r.ID = fmt.Sprintf("REQ-%d", next)
		next++
		d.Issues = append(d.Issues, spec.Issue{Line: r.Line, ID: r.ID, Message: "requirement has no id",
			Fix: fmt.Sprintf("start it with **%s** so the id stays the same when the file changes", r.ID)})
		for j := range d.Issues {
			if d.Issues[j].Line == r.Line && d.Issues[j].ID == "" {
				d.Issues[j].ID = r.ID
			}
		}
	}
	return d
}

func splitLines(b []byte) []string {
	var out []string
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for s.Scan() {
		out = append(out, strings.TrimRight(s.Text(), "\r"))
	}
	return out
}

func isContinuation(line string) bool {
	if strings.TrimSpace(line) == "" || bulletRe.MatchString(line) || headingRe.MatchString(line) {
		return false
	}
	return strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")
}

var keywords = map[string]string{"while": "precondition", "when": "trigger", "if": "condition", "where": "feature"}

var patternOf = map[string]string{"while": spec.State, "when": spec.Event, "if": spec.Unwanted, "where": spec.Optional}

// Classify works out which EARS pattern a sentence uses and splits it into
// its parts. If it matches none, it returns an issue with a suggested
// rewrite; the caller keeps the requirement either way.
func Classify(text string) (string, *spec.Parts, *spec.Issue) {
	body := strings.TrimSuffix(strings.TrimSpace(text), ".")
	locs := shallRe.FindAllStringIndex(body, -1)
	switch {
	case len(locs) == 0:
		return "", nil, &spec.Issue{Message: "no \"shall\", so this isn't an EARS requirement", Fix: suggest(body)}
	case len(locs) > 1:
		return "", nil, &spec.Issue{Message: "more than one \"shall\": this reads as two requirements",
			Fix: "split it into one requirement per \"shall\""}
	}
	head := strings.TrimSpace(body[:locs[0][0]])
	response := strings.TrimSpace(body[locs[0][1]:])
	if head == "" || response == "" {
		return "", nil, &spec.Issue{Message: "missing the system or what it shall do",
			Fix: "write it as \"the <system> shall <response>\""}
	}

	// Split the head on commas, keeping commas inside a clause.
	var pieces []string
	for _, p := range strings.Split(head, ", ") {
		if len(pieces) > 0 && keyword(p) == "" && !startsWith(p, "then ") && !startsWith(p, "the ") {
			pieces[len(pieces)-1] += ", " + p
			continue
		}
		pieces = append(pieces, p)
	}
	system := pieces[len(pieces)-1]
	clauses := pieces[:len(pieces)-1]
	if startsWith(system, "then ") {
		system = system[len("then "):]
	}
	if len(clauses) == 0 && keyword(system) != "" {
		return "", nil, &spec.Issue{Message: "the clause before \"shall\" needs a comma and a system",
			Fix: "write it as \"" + capital(keywordWord(system)) + " <...>, the <system> shall <response>\""}
	}

	parts := &spec.Parts{System: system, Response: response}
	pattern := spec.Ubiquitous
	for _, c := range clauses {
		kw := keyword(c)
		if kw == "" {
			return "", nil, &spec.Issue{Message: fmt.Sprintf("%q doesn't start with While, When, If or Where", c),
				Fix: "start each clause with While, When, If or Where"}
		}
		value := strings.TrimSpace(c[len(kw):])
		switch keywords[kw] {
		case "precondition":
			parts.Precondition = join(parts.Precondition, value)
		case "trigger":
			parts.Trigger = join(parts.Trigger, value)
		case "condition":
			parts.Condition = join(parts.Condition, value)
		case "feature":
			parts.Feature = join(parts.Feature, value)
		}
		if pattern == spec.Ubiquitous {
			pattern = patternOf[kw]
		} else {
			pattern = spec.Complex
		}
	}
	return pattern, parts, nil
}

func keyword(s string) string {
	w := keywordWord(s)
	if _, ok := keywords[w]; ok {
		return w
	}
	return ""
}

func keywordWord(s string) string {
	w, _, _ := strings.Cut(strings.TrimSpace(s), " ")
	return strings.ToLower(w)
}

func startsWith(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var modalRe = regexp.MustCompile(`(?i)\b(must|should|will|needs to|has to|is required to)\b`)

// suggest proposes an EARS rewrite of a sentence that has no "shall".
func suggest(s string) string {
	if m := modalRe.FindStringIndex(s); m != nil {
		rewrite := s[:m[0]] + "shall" + s[m[1]:]
		if !startsWith(rewrite, "the ") && keyword(rewrite) == "" {
			rewrite = "The " + rewrite
		}
		return fmt.Sprintf("try: %q", rewrite+".")
	}
	return "write it as \"When <trigger>, the <system> shall <response>.\" or \"The <system> shall <response>.\""
}

// Write renders a document as EARS markdown that Parse reads back to the
// same requirements and scenarios.
func (Format) Write(d *spec.Doc) ([]byte, error) {
	var b bytes.Buffer
	title := d.Title
	if title == "" {
		title = "Requirements"
	}
	fmt.Fprintf(&b, "# %s\n", title)
	if len(d.Requirements) > 0 {
		b.WriteString("\n## Requirements\n\n")
		for _, r := range d.Requirements {
			if strings.ContainsAny(r.Text, "\n") {
				return nil, fmt.Errorf("%s: requirement text has a line break", r.ID)
			}
			fmt.Fprintf(&b, "- **%s** %s\n", r.ID, r.Text)
		}
	}
	if len(d.Scenarios) > 0 {
		b.WriteString("\n## Scenarios\n")
		for _, sc := range d.Scenarios {
			fmt.Fprintf(&b, "\n### %s %s\n", sc.ID, sc.Title)
			if len(sc.Covers) > 0 {
				fmt.Fprintf(&b, "\nCovers: %s\n", strings.Join(sc.Covers, ", "))
			}
			if len(sc.Given)+len(sc.When)+len(sc.Then) > 0 {
				b.WriteString("\n")
			}
			for _, step := range []struct {
				kw    string
				lines []string
			}{{"Given", sc.Given}, {"When", sc.When}, {"Then", sc.Then}} {
				for i, l := range step.lines {
					kw := step.kw
					if i > 0 {
						kw = "And"
					}
					fmt.Fprintf(&b, "- %s %s\n", kw, l)
				}
			}
		}
	}
	return b.Bytes(), nil
}

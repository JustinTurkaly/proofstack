// Package gherkin reads and writes requirements written as Gherkin (BDD)
// .feature files, using the official Cucumber parser.
//
// Each Rule becomes one requirement, and so does a Feature that holds
// scenarios directly or carries an id tag. A scenario covers the Rule or
// Feature it sits in. Ids come from tags:
//
//	Feature: Sync campaigns to a partner ad API
//
//	  @REQ-1
//	  Rule: When a sync is requested, the API shall queue a job.
//
//	    @SC-1 @REQ-4
//	    Scenario: Happy path
//	      Given an advertiser exists
//	      When I request a sync
//	      Then a job is queued
//
// On a scenario, a tag that names a requirement adds it to what the
// scenario covers (REQ-4 above), and the first other id tag is the
// scenario's own id. A Rule or Feature name that says "shall" is read as
// EARS, so a .feature file can carry the same requirements as an EARS file.
package gherkin

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v39"
	messages "github.com/cucumber/messages/go/v32"

	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/formats/spec/ears"
)

// Format is the Gherkin front end.
type Format struct{}

var _ spec.Format = Format{}

// Name is the format's name on the command line.
func (Format) Name() string { return "gherkin" }

// Detect claims .feature files.
func (Format) Detect(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".feature")
}

// Read parses one or more .feature files into one document. A file that
// isn't valid Gherkin gives a *spec.SyntaxError with its line and column.
func (Format) Read(paths []string) (*spec.Doc, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no files to read")
	}
	var out *spec.Doc
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		d, err := Parse(b, p)
		if err != nil {
			return nil, err
		}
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
	idTagRe = regexp.MustCompile(`^@([A-Za-z][A-Za-z0-9_.-]*-\d+[A-Za-z0-9_.-]*)$`)
	errRe   = regexp.MustCompile(`^\((\d+):(\d+)\): (.*)$`)
	shallRe = regexp.MustCompile(`(?i)\bshall\b`)
	numRe   = regexp.MustCompile(`^([A-Za-z]+)-(\d+)$`)
	paramRe = regexp.MustCompile(`<([^<>]+)>`)
)

// Parse reads one .feature file.
func Parse(b []byte, path string) (*spec.Doc, error) {
	gd, err := gherkin.ParseGherkinDocument(bytes.NewReader(b), (&messages.Incrementing{}).NewId)
	if err != nil {
		return nil, syntaxError(err, path)
	}
	d := &spec.Doc{Schema: spec.Schema, Source: spec.Source{Format: "gherkin", Path: path}}
	f := gd.Feature
	if f == nil {
		return d, nil // an empty file, or only comments
	}
	d.Title = f.Name
	r := &reader{doc: d, reqs: map[string]bool{}, next: map[string]int{}}
	r.collectIDs(f)

	var featureBG []*messages.Step
	var direct []*messages.Scenario
	var rules []*messages.Rule
	for _, c := range f.Children {
		switch {
		case c.Background != nil:
			featureBG = c.Background.Steps
		case c.Scenario != nil:
			direct = append(direct, c.Scenario)
		case c.Rule != nil:
			rules = append(rules, c.Rule)
		}
	}
	featureID := firstID(f.Tags)
	if featureID != "" || (len(direct) > 0 && len(rules) == 0) {
		featureID = r.requirement(featureID, f.Name, int(f.Location.Line), "Feature")
	}
	for _, sc := range direct {
		r.scenario(sc, featureID, featureBG)
	}
	for _, rule := range rules {
		id := r.requirement(firstID(rule.Tags), rule.Name, int(rule.Location.Line), "Rule")
		bg := featureBG
		var scs []*messages.Scenario
		for _, c := range rule.Children {
			switch {
			case c.Background != nil:
				bg = append(append([]*messages.Step{}, featureBG...), c.Background.Steps...)
			case c.Scenario != nil:
				scs = append(scs, c.Scenario)
			}
		}
		for _, sc := range scs {
			r.scenario(sc, id, bg)
		}
	}
	return d, nil
}

// syntaxError turns the parser's errors, which read "(line:col): message",
// into one *spec.SyntaxError for the first of them.
func syntaxError(err error, path string) error {
	lines := strings.Split(err.Error(), "\n")
	var found []*spec.SyntaxError
	for _, l := range lines {
		if m := errRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			line, _ := strconv.Atoi(m[1])
			col, _ := strconv.Atoi(m[2])
			found = append(found, &spec.SyntaxError{Path: path, Line: line, Column: col, Message: plain(m[3])})
		}
	}
	if len(found) == 0 {
		return &spec.SyntaxError{Path: path, Line: 1, Column: 1, Message: err.Error()}
	}
	found[0].More = len(found) - 1
	return found[0]
}

var tokenWords = map[string]string{
	"#FeatureLine": "Feature:", "#RuleLine": "Rule:", "#BackgroundLine": "Background:",
	"#ScenarioLine": "Scenario:", "#ExamplesLine": "Examples:", "#StepLine": "a step",
	"#TagLine": "a tag", "#TableRow": "a table row", "#DocStringSeparator": "a doc string",
}

// plain rewrites the parser's "expected: #EOF, #StepLine, ..., got 'x'" in
// words a person can act on.
func plain(msg string) string {
	want, got, ok := strings.Cut(strings.TrimPrefix(msg, "expected: "), ", got ")
	if !ok || want == msg {
		return msg
	}
	var words []string
	for _, t := range strings.Split(want, ", ") {
		if w, ok := tokenWords[t]; ok {
			words = append(words, w)
		}
	}
	got = strings.TrimSpace(strings.Trim(got, "'"))
	if len(words) == 0 {
		return fmt.Sprintf("didn't expect %q here", got)
	}
	return fmt.Sprintf("didn't expect %q here; expected %s", got, strings.Join(words, ", "))
}

type reader struct {
	doc  *spec.Doc
	reqs map[string]bool // ids of the Rules and Features that are requirements
	next map[string]int  // next free number per id prefix, such as REQ or SC
}

// collectIDs finds every id in use before any is made up, so a made-up id
// never takes one that appears later in the file.
func (r *reader) collectIDs(f *messages.Feature) {
	note := func(tags []*messages.Tag) {
		for _, t := range tags {
			if m := idTagRe.FindStringSubmatch(t.Name); m != nil {
				r.used(m[1])
			}
		}
	}
	reqTag := func(tags []*messages.Tag) {
		if id := firstID(tags); id != "" {
			r.reqs[id] = true
		}
	}
	note(f.Tags)
	reqTag(f.Tags)
	for _, c := range f.Children {
		if c.Scenario != nil {
			note(c.Scenario.Tags)
		}
		if c.Rule != nil {
			note(c.Rule.Tags)
			reqTag(c.Rule.Tags)
			for _, rc := range c.Rule.Children {
				if rc.Scenario != nil {
					note(rc.Scenario.Tags)
				}
			}
		}
	}
}

func (r *reader) used(id string) {
	if m := numRe.FindStringSubmatch(id); m != nil {
		if n, _ := strconv.Atoi(m[2]); n >= r.next[m[1]] {
			r.next[m[1]] = n + 1
		}
	}
}

func (r *reader) newID(prefix string) string {
	if r.next[prefix] == 0 {
		r.next[prefix] = 1
	}
	id := fmt.Sprintf("%s-%d", prefix, r.next[prefix])
	r.next[prefix]++
	return id
}

// requirement adds a Rule or Feature as a requirement and returns its id.
func (r *reader) requirement(id, name string, line int, kind string) string {
	if id == "" {
		id = r.newID("REQ")
		r.doc.Issues = append(r.doc.Issues, spec.Issue{Line: line, ID: id, Message: strings.ToLower(kind) + " has no id",
			Fix: fmt.Sprintf("tag it @%s so the id stays the same when the file changes", id)})
	}
	r.reqs[id] = true
	req := spec.Requirement{ID: id, Text: strings.TrimSpace(name), Line: line}
	if shallRe.MatchString(req.Text) {
		pattern, parts, problem := ears.Classify(req.Text)
		req.Pattern, req.Parts = pattern, parts
		if problem != nil {
			problem.Line, problem.ID = line, id
			r.doc.Issues = append(r.doc.Issues, *problem)
		}
	}
	r.doc.Requirements = append(r.doc.Requirements, req)
	return id
}

// scenario adds a Scenario, or one per examples row of a Scenario Outline.
func (r *reader) scenario(sc *messages.Scenario, covers string, background []*messages.Step) {
	line := int(sc.Location.Line)
	id := ""
	var extra []string
	for _, t := range sc.Tags {
		m := idTagRe.FindStringSubmatch(t.Name)
		switch {
		case m == nil:
		case r.reqs[m[1]] || id != "":
			extra = append(extra, m[1])
		default:
			id = m[1]
		}
	}
	if id == "" {
		id = r.newID("SC")
		r.doc.Issues = append(r.doc.Issues, spec.Issue{Line: line, ID: id, Message: "scenario has no id",
			Fix: fmt.Sprintf("tag it @%s so the id stays the same when the file changes", id)})
	}
	var cov []string
	if covers != "" {
		cov = append(cov, covers)
	}
	for _, e := range extra {
		if e != covers {
			cov = append(cov, e)
		}
	}
	steps := append(append([]*messages.Step{}, background...), sc.Steps...)

	var rows [][2][]string // header and values of each examples row
	var rowLines []int
	for _, ex := range sc.Examples {
		if ex.TableHeader == nil {
			continue
		}
		head := cells(ex.TableHeader)
		for _, row := range ex.TableBody {
			rows = append(rows, [2][]string{head, cells(row)})
			rowLines = append(rowLines, int(row.Location.Line))
		}
	}
	if len(rows) == 0 {
		if len(sc.Examples) > 0 || paramRe.MatchString(sc.Name) {
			r.doc.Issues = append(r.doc.Issues, spec.Issue{Line: line, ID: id, Message: "scenario outline has no example rows, so it was kept as written",
				Fix: "add an Examples table with one row per case"})
		}
		r.add(spec.Scenario{ID: id, Title: sc.Name, Covers: cov, Line: line}, steps, nil)
		return
	}
	for i, row := range rows {
		vals := map[string]string{}
		var pairs []string
		for j, h := range row[0] {
			if j < len(row[1]) {
				vals[h] = row[1][j]
				pairs = append(pairs, h+"="+row[1][j])
			}
		}
		title := fill(sc.Name, vals)
		if title == sc.Name {
			title = fmt.Sprintf("%s (%s)", sc.Name, strings.Join(pairs, ", "))
		}
		r.add(spec.Scenario{ID: fmt.Sprintf("%s.%d", id, i+1), Title: title, Covers: cov, Line: rowLines[i]}, steps, vals)
	}
}

// add fills a scenario's Given, When and Then from its steps and appends it.
func (r *reader) add(sc spec.Scenario, steps []*messages.Step, vals map[string]string) {
	var last *[]string
	for _, st := range steps {
		text := fill(stepText(st), vals)
		switch st.KeywordType {
		case messages.StepKeywordType_CONTEXT:
			last = &sc.Given
		case messages.StepKeywordType_ACTION:
			last = &sc.When
		case messages.StepKeywordType_OUTCOME:
			last = &sc.Then
		default: // And, But and * keep the kind of the step before
			if last == nil {
				last = &sc.Given
			}
		}
		*last = append(*last, text)
	}
	r.doc.Scenarios = append(r.doc.Scenarios, sc)
}

// stepText keeps a step's data table or doc string on the step's one line,
// since Spec IR steps are sentences.
func stepText(st *messages.Step) string {
	text := strings.TrimSpace(st.Text)
	if st.DataTable != nil {
		for _, row := range st.DataTable.Rows {
			text += " | " + strings.Join(cells(row), " | ") + " |"
		}
	}
	if st.DocString != nil {
		text += " " + strconv.Quote(st.DocString.Content)
	}
	return text
}

func cells(row *messages.TableRow) []string {
	out := make([]string, len(row.Cells))
	for i, c := range row.Cells {
		out[i] = c.Value
	}
	return out
}

func fill(s string, vals map[string]string) string {
	if len(vals) == 0 {
		return s
	}
	return paramRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := vals[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

func firstID(tags []*messages.Tag) string {
	for _, t := range tags {
		if m := idTagRe.FindStringSubmatch(t.Name); m != nil {
			return m[1]
		}
	}
	return ""
}

// Write renders a document as a .feature file that Parse reads back to the
// same requirements and scenarios. Each requirement becomes a tagged Rule
// holding the scenarios that cover it first; scenarios that cover none of
// the requirements sit under the Feature.
func (Format) Write(d *spec.Doc) ([]byte, error) {
	var b bytes.Buffer
	title := d.Title
	if title == "" {
		title = "Requirements"
	}
	if err := oneLine("title", title); err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "Feature: %s\n", title)

	reqs := map[string]bool{}
	for _, r := range d.Requirements {
		reqs[r.ID] = true
	}
	under := map[string][]spec.Scenario{}
	var loose []spec.Scenario
	for _, sc := range d.Scenarios {
		if len(sc.Covers) > 0 && reqs[sc.Covers[0]] {
			under[sc.Covers[0]] = append(under[sc.Covers[0]], sc)
		} else {
			loose = append(loose, sc)
		}
	}
	for _, sc := range loose {
		if err := writeScenario(&b, sc, "  ", 0); err != nil {
			return nil, err
		}
	}
	for _, r := range d.Requirements {
		if err := oneLine(r.ID, r.Text); err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "\n  @%s\n  Rule: %s\n", r.ID, r.Text)
		for _, sc := range under[r.ID] {
			if err := writeScenario(&b, sc, "    ", 1); err != nil {
				return nil, err
			}
		}
	}
	return b.Bytes(), nil
}

// writeScenario writes one scenario. skip is how many of its covers the
// place it is written already says (the Rule it sits under).
func writeScenario(b *bytes.Buffer, sc spec.Scenario, indent string, skip int) error {
	if err := oneLine(sc.ID, sc.Title); err != nil {
		return err
	}
	tags := []string{"@" + sc.ID}
	for _, c := range sc.Covers[min(skip, len(sc.Covers)):] {
		tags = append(tags, "@"+c)
	}
	fmt.Fprintf(b, "\n%s%s\n%sScenario: %s\n", indent, strings.Join(tags, " "), indent, sc.Title)
	for _, step := range []struct {
		kw    string
		lines []string
	}{{"Given", sc.Given}, {"When", sc.When}, {"Then", sc.Then}} {
		for i, l := range step.lines {
			if err := oneLine(sc.ID, l); err != nil {
				return err
			}
			kw := step.kw
			if i > 0 {
				kw = "And"
			}
			fmt.Fprintf(b, "%s  %s %s\n", indent, kw, l)
		}
	}
	return nil
}

func oneLine(id, s string) error {
	if strings.ContainsAny(s, "\r\n") {
		return errors.New(id + ": text has a line break, which Gherkin can't hold on one line")
	}
	return nil
}

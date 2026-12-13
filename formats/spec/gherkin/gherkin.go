// Package gherkin reads and writes requirements written as Gherkin (BDD)
// .feature files, using the official Cucumber parser.
//
// Each Rule becomes one requirement, and so does a Feature that has an id
// tag or no Rules. A scenario covers the Rule it sits in and a Feature that
// is a requirement. Ids come from tags:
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
	"slices"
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
// Ids are shared across the files, so a made-up id never repeats one that
// another file uses.
func (Format) Read(paths []string) (*spec.Doc, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no files to read")
	}
	var files []file
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		gd, err := parse(b, p)
		if err != nil {
			return nil, err
		}
		files = append(files, file{p, gd})
	}
	return build(files), nil
}

// Parse reads one .feature file.
func Parse(b []byte, path string) (*spec.Doc, error) {
	gd, err := parse(b, path)
	if err != nil {
		return nil, err
	}
	return build([]file{{path, gd}}), nil
}

var (
	idTagRe = regexp.MustCompile(`^@([A-Za-z][A-Za-z0-9_.-]*-\d+[A-Za-z0-9_.-]*)$`)
	errRe   = regexp.MustCompile(`^\((\d+):(\d+)\): (.*)$`)
	shallRe = regexp.MustCompile(`(?i)\bshall\b`)
	numRe   = regexp.MustCompile(`^([A-Za-z]+)-(\d+)$`)
	paramRe = regexp.MustCompile(`<([^<>]+)>`)
)

type file struct {
	path string
	gd   *messages.GherkinDocument
}

func parse(b []byte, path string) (*messages.GherkinDocument, error) {
	gd, err := gherkin.ParseGherkinDocument(bytes.NewReader(b), (&messages.Incrementing{}).NewId)
	if err != nil {
		return nil, syntaxError(err, path)
	}
	return gd, nil
}

func build(files []file) *spec.Doc {
	d := &spec.Doc{Schema: spec.Schema, Source: spec.Source{Format: "gherkin"}}
	if len(files) == 1 {
		d.Source.Path = files[0].path
	}
	r := &reader{doc: d, reqs: map[string]bool{}, next: map[string]int{}, seen: map[string]bool{}}
	for _, f := range files {
		if f.gd.Feature != nil {
			r.collectIDs(f.gd.Feature)
		}
	}
	for _, f := range files {
		if f.gd.Feature == nil {
			continue // an empty file, or only comments
		}
		if d.Title == "" {
			d.Title = f.gd.Feature.Name
		}
		r.feature(f.gd.Feature)
	}
	return d
}

// feature adds a Feature's requirements and scenarios. Each Rule is a
// requirement; so is the Feature when it has an id tag, or when it has no
// Rules. Scenarios cover the Rule they sit in and a Feature that is a
// requirement. Scenarios beside Rules in an untagged Feature cover only
// what their tags name.
func (r *reader) feature(f *messages.Feature) {
	if dl := gherkin.DialectsBuiltin().GetDialect(f.Language); dl != nil {
		r.outline = dl.ScenarioOutlineKeywords()
	}
	var bg []*messages.Step
	var direct []*messages.Scenario
	var rules []*messages.Rule
	for _, c := range f.Children {
		switch {
		case c.Background != nil:
			bg = c.Background.Steps
		case c.Scenario != nil:
			direct = append(direct, c.Scenario)
		case c.Rule != nil:
			rules = append(rules, c.Rule)
		}
	}
	var featureCovers []string
	if id := firstID(f.Tags); id != "" || (len(direct) > 0 && len(rules) == 0) {
		featureCovers = []string{r.requirement(id, f.Name, int(f.Location.Line), "feature")}
	}
	for _, sc := range direct {
		r.scenario(sc, featureCovers, bg)
	}
	for _, rule := range rules {
		covers := append([]string{r.requirement(firstID(rule.Tags), rule.Name, int(rule.Location.Line), "rule")}, featureCovers...)
		ruleBG := bg
		for _, c := range rule.Children {
			if c.Background != nil {
				ruleBG = append(append([]*messages.Step{}, bg...), c.Background.Steps...)
			}
		}
		for _, c := range rule.Children {
			if c.Scenario != nil {
				r.scenario(c.Scenario, covers, ruleBG)
			}
		}
	}
}

// syntaxError turns the parser's errors, which read "(line:col): message",
// into one *spec.SyntaxError for the first of them.
func syntaxError(err error, path string) error {
	var found []*spec.SyntaxError
	for _, l := range strings.Split(err.Error(), "\n") {
		if m := errRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			line, _ := strconv.Atoi(m[1])
			col, _ := strconv.Atoi(m[2])
			found = append(found, &spec.SyntaxError{Path: path, Line: line, Column: max(col, 1), Message: plain(m[3])})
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

// plain rewrites the parser's "expected: #EOF, #StepLine, ..., got 'x'" and
// "unexpected end of file, expected: ..." in words a person can act on.
func plain(msg string) string {
	if want, ok := strings.CutPrefix(msg, "unexpected end of file, expected: "); ok {
		if w := tokens(want); w != "" {
			return "the file ends too early; expected " + w
		}
		return "the file ends too early"
	}
	rest, ok := strings.CutPrefix(msg, "expected: ")
	if !ok {
		return msg
	}
	want, got, ok := strings.Cut(rest, ", got ")
	if !ok {
		return msg
	}
	got = strings.TrimSpace(strings.Trim(got, "'"))
	if w := tokens(want); w != "" {
		return fmt.Sprintf("didn't expect %q here; expected %s", got, w)
	}
	return fmt.Sprintf("didn't expect %q here", got)
}

func tokens(list string) string {
	var words []string
	for _, t := range strings.Split(list, ", ") {
		if w, ok := tokenWords[t]; ok {
			words = append(words, w)
		}
	}
	return strings.Join(words, ", ")
}

type reader struct {
	doc     *spec.Doc
	reqs    map[string]bool // ids of the Rules and Features that are requirements
	next    map[string]int  // next free number per id prefix, such as REQ or SC
	seen    map[string]bool // ids already given to a requirement or scenario
	outline []string        // the Feature's words for Scenario Outline
}

// collectIDs finds every id in use before any is made up, so a made-up id
// never takes one that appears later.
func (r *reader) collectIDs(f *messages.Feature) {
	mark := func(tags []*messages.Tag, requirement bool) {
		l := ids(tags)
		for _, id := range l {
			r.used(id)
		}
		if requirement && len(l) > 0 {
			r.reqs[l[0]] = true
		}
	}
	mark(f.Tags, true)
	for _, c := range f.Children {
		if c.Scenario != nil {
			mark(c.Scenario.Tags, false)
		}
		if c.Rule != nil {
			mark(c.Rule.Tags, true)
			for _, rc := range c.Rule.Children {
				if rc.Scenario != nil {
					mark(rc.Scenario.Tags, false)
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

func (r *reader) issue(line int, id, message, fix string) {
	r.doc.Issues = append(r.doc.Issues, spec.Issue{Line: line, ID: id, Message: message, Fix: fix})
}

// noID makes up the next free id for something untagged, with an issue
// saying which tag to add.
func (r *reader) noID(prefix, kind string, line int) string {
	n := max(r.next[prefix], 1)
	r.next[prefix] = n + 1
	id := fmt.Sprintf("%s-%d", prefix, n)
	r.issue(line, id, kind+" has no id", fmt.Sprintf("tag it @%s so the id stays the same when the file changes", id))
	return id
}

// claim notes that id is taken, with an issue when something already has it.
func (r *reader) claim(id string, line int) {
	if r.seen[id] {
		r.issue(line, id, "id "+id+" is used twice", "give each requirement and scenario its own id")
	}
	r.seen[id] = true
}

// requirement adds a Rule or Feature as a requirement and returns its id.
func (r *reader) requirement(id, name string, line int, kind string) string {
	if id == "" {
		id = r.noID("REQ", kind, line)
	}
	r.claim(id, line)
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
// On top of covers, it covers each requirement its tags name; its first
// other id tag is its own id.
func (r *reader) scenario(sc *messages.Scenario, covers []string, background []*messages.Step) {
	line := int(sc.Location.Line)
	id := ""
	var cov []string
	cov = append(cov, covers...)
	for _, t := range ids(sc.Tags) {
		switch {
		case !r.reqs[t] && id == "":
			id = t
		case !slices.Contains(cov, t):
			cov = append(cov, t)
		}
	}
	if id == "" {
		id = r.noID("SC", "scenario", line)
	}
	steps := append(append([]*messages.Step{}, background...), sc.Steps...)

	type row struct {
		vals  map[string]string
		pairs []string
		line  int
	}
	var rows []row
	for _, ex := range sc.Examples {
		if ex.TableHeader == nil {
			continue
		}
		head := cells(ex.TableHeader)
		for _, tr := range ex.TableBody {
			rw := row{vals: map[string]string{}, line: int(tr.Location.Line)}
			for j, v := range cells(tr) {
				if j < len(head) {
					rw.vals[head[j]] = v
					rw.pairs = append(rw.pairs, head[j]+"="+v)
				}
			}
			rows = append(rows, rw)
		}
	}
	if len(rows) == 0 {
		if len(sc.Examples) > 0 || slices.Contains(r.outline, sc.Keyword) {
			r.issue(line, id, "scenario outline has no example rows, so it was kept as written", "add an Examples table with one row per case")
		}
		r.add(spec.Scenario{ID: id, Title: sc.Name, Covers: cov, Line: line}, steps, nil)
		return
	}
	for i, rw := range rows {
		title := fill(sc.Name, rw.vals)
		if title == sc.Name {
			title = fmt.Sprintf("%s (%s)", sc.Name, strings.Join(rw.pairs, ", "))
		}
		r.add(spec.Scenario{ID: fmt.Sprintf("%s.%d", id, i+1), Title: title, Covers: cov, Line: rw.line}, steps, rw.vals)
	}
}

// add fills a scenario's Given, When and Then from its steps and appends it.
func (r *reader) add(sc spec.Scenario, steps []*messages.Step, vals map[string]string) {
	r.claim(sc.ID, sc.Line)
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

// ids returns the ids among tags, in order. An id tag is a letter, a dash
// and a number, such as @REQ-1 or @SC-4.1; @smoke and @wip are not ids.
func ids(tags []*messages.Tag) []string {
	var out []string
	for _, t := range tags {
		if m := idTagRe.FindStringSubmatch(t.Name); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func firstID(tags []*messages.Tag) string {
	if l := ids(tags); len(l) > 0 {
		return l[0]
	}
	return ""
}

// Write renders a document as a .feature file that Parse reads back to the
// same requirements and scenarios. Each requirement becomes a tagged Rule
// holding the scenarios whose first cover it is, and other scenarios sit
// under the Feature. When grouping them that way would change the order of
// the scenarios, they all sit under the Feature with every cover as a tag,
// and the Rules follow with no scenarios.
//
// Every id must be a Gherkin id tag (a letter, a dash and a number), and a
// document with scenarios needs a requirement: a Feature holding scenarios
// and no Rules reads back as a requirement itself.
func (Format) Write(d *spec.Doc) ([]byte, error) {
	if len(d.Requirements) == 0 && len(d.Scenarios) > 0 {
		return nil, errors.New("a .feature file can't hold scenarios with no requirements: they would read back as covering the Feature")
	}
	reqs := map[string]bool{}
	for _, r := range d.Requirements {
		if err := tagID(r.ID); err != nil {
			return nil, err
		}
		reqs[r.ID] = true
	}
	for _, sc := range d.Scenarios {
		for _, id := range append([]string{sc.ID}, sc.Covers...) {
			if err := tagID(id); err != nil {
				return nil, err
			}
		}
	}
	if err := oneLine("title", d.Title); err != nil {
		return nil, err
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
	grouped := loose
	for _, r := range d.Requirements {
		grouped = append(grouped[:len(grouped):len(grouped)], under[r.ID]...)
	}
	if !slices.EqualFunc(grouped, d.Scenarios, func(a, b spec.Scenario) bool { return a.ID == b.ID }) {
		loose, under = d.Scenarios, nil
	}

	var b bytes.Buffer
	b.WriteString(strings.TrimRight("Feature: "+d.Title, " ") + "\n")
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

func tagID(id string) error {
	if !idTagRe.MatchString("@" + id) {
		return fmt.Errorf("%q can't be a Gherkin tag: ids need a letter, a dash and a number, such as REQ-1", id)
	}
	return nil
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

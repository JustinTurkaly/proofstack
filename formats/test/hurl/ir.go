package hurl

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// MetaFile, Meta and ReadMeta are shared by every back end.
const MetaFile = plan.MetaFile

// Meta is the content of proofstack.json.
type Meta = plan.Meta

// ReadMeta reads proofstack.json, if the folder has one.
func ReadMeta(dir string) (Meta, error) { return plan.ReadMeta(dir) }

func hurlFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".hurl") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("%w in %s", ErrNoTests, dir)
	}
	return files, nil
}

// ReadPlan reads a folder of .hurl files, and proofstack.json if present,
// into Plan IR.
func ReadPlan(dir string) (*plan.Plan, error) {
	p, _, err := readPlan(dir)
	return p, err
}

// assertLines maps each step id to the file lines of its checks, in the
// same order as the step's expects. A run uses it to match Hurl's results.
type assertLines map[string][]int

func readPlan(dir string) (*plan.Plan, assertLines, error) {
	files, err := hurlFiles(dir)
	if err != nil {
		return nil, nil, err
	}
	m, err := ReadMeta(dir)
	if err != nil {
		return nil, nil, err
	}
	p := &plan.Plan{Schema: plan.Schema, Title: m.Title, Ticket: m.Ticket, Spec: m.Spec, Target: m.Target, Vars: m.Vars, Groups: m.Groups}
	if p.Title == "" {
		p.Title = titleFromFile(filepath.Base(filepath.Clean(dir)) + ".hurl")
	}
	if p.Vars == nil {
		if vars, err := readVars(dir); err == nil {
			for _, kv := range vars {
				p.Vars = append(p.Vars, plan.Var{Name: kv[0], Value: kv[1]})
			}
		}
	}
	lines := assertLines{}
	for i, name := range files {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		sc, err := readScenario(name, string(b), i+1, lines)
		if err != nil {
			return nil, nil, err
		}
		p.Scenarios = append(p.Scenarios, sc)
	}
	m.ApplyRequires(p)
	return p, lines, nil
}

var reMetaLine = regexp.MustCompile(`^#\s*@(scenario|step)\s+(\S+)(.*)$`)

type idMeta struct {
	line     int // 0-based line of the @ comment
	id       string
	covers   []string
	critical bool
}

func parseMetaLine(l string, i int) (kind string, m idMeta, ok bool) {
	mm := reMetaLine.FindStringSubmatch(strings.TrimSpace(l))
	if mm == nil {
		return "", m, false
	}
	m = idMeta{line: i, id: mm[2]}
	for _, f := range strings.Fields(mm[3]) {
		if v, ok := strings.CutPrefix(f, "covers="); ok && v != "" {
			m.covers = strings.Split(v, ",")
		} else if f == "critical" {
			m.critical = true
		}
	}
	return mm[1], m, true
}

// readScenario turns one file into a scenario. The @scenario and @step
// comments give stable ids; without them ids are SC-n and SC-n.k.
func readScenario(file, text string, n int, lines assertLines) (plan.Scenario, error) {
	src := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	sqls, err := extractSQL(file, src)
	if err != nil {
		return plan.Scenario{}, err
	}
	var scMeta *idMeta
	var stepMetas []idMeta
	for i, l := range src {
		kind, m, ok := parseMetaLine(l, i)
		if !ok {
			continue
		}
		if kind == "scenario" && scMeta == nil {
			scMeta = &m
		} else if kind == "step" {
			stepMetas = append(stepMetas, m)
		}
		src[i] = "#" // keep line numbers; an empty comment joins no block
	}
	parsed := parseLines(src)
	sc := plan.Scenario{
		ID:      fmt.Sprintf("SC-%d", n),
		Title:   parsed.Title,
		Summary: parsed.Summary,
		Source:  &plan.Source{File: file, Line: 1},
	}
	if sc.Title == "" {
		sc.Title = titleFromFile(file)
	}
	if scMeta != nil {
		sc.ID, sc.Covers, sc.Critical = scMeta.id, scMeta.covers, scMeta.critical
	}
	sc.Steps = []plan.Step{}
	q := 0 // the next sql step to place
	addSQL := func(before int) {
		for q < len(sqls) && (before < 0 || sqls[q].line+1 < before) {
			step := sqls[q].step
			step.ID = fmt.Sprintf("%s.%d", sc.ID, len(sc.Steps)+1)
			if m := sqls[q].meta; m != nil {
				step.ID, step.Covers, step.Critical = m.id, m.covers, m.critical
			}
			sc.Steps = append(sc.Steps, step)
			q++
		}
	}
	for k, st := range parsed.Steps {
		addSQL(st.Line)
		step, expectLines := readStep(st)
		step.ID = fmt.Sprintf("%s.%d", sc.ID, len(sc.Steps)+1)
		step.Source = &plan.Source{File: file, Line: st.Line}
		// The @step comment closest above this request names it.
		for _, m := range stepMetas {
			if m.line+1 < st.Line && (k == 0 || m.line+1 > parsed.Steps[k-1].Line) {
				step.ID, step.Covers, step.Critical = m.id, m.covers, m.critical
			}
		}
		lines[step.ID] = expectLines
		sc.Steps = append(sc.Steps, step)
	}
	addSQL(-1)
	return sc, nil
}

var reRequestSection = regexp.MustCompile(`^\[([A-Za-z]+)\]\s*$`)

// startsBody reports whether a trimmed line after the headers and request
// sections starts the body.
func startsBody(t string) bool {
	return strings.HasPrefix(t, "`") || (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && !reRequestSection.MatchString(t)
}

// readStep turns one entry into a typed http step, or, when it uses Hurl
// features the typed fields can't hold, a native step that keeps the code.
func readStep(st Step) (plan.Step, []int) {
	var lines []int
	for _, c := range st.Asserts {
		lines = append(lines, c.Line)
	}
	native := plan.Step{Kind: plan.KindNative, Name: st.What, Native: &plan.Native{Format: "hurl", Code: st.Source}}

	req := &plan.Request{Method: st.Method, URL: st.URL}
	for _, h := range st.Headers {
		req.Headers = append(req.Headers, plan.Pair{Name: h[0], Value: h[1]})
	}
	// Sections before the response: only [Options] retry and the query.
	section := ""
	for _, l := range strings.Split(st.Source, "\n")[1:] {
		t := strings.TrimSpace(l)
		if reResponse.MatchString(t) || startsBody(t) {
			break
		}
		if m := reRequestSection.FindStringSubmatch(t); m != nil {
			section = m[1]
			if section != "Options" && section != "Query" && section != "QueryStringParams" {
				return native, lines
			}
			continue
		}
		if (section == "Query" || section == "QueryStringParams") && t != "" && !strings.HasPrefix(t, "#") {
			kv := reKeyVal.FindStringSubmatch(t)
			if kv == nil {
				return native, lines
			}
			req.Query = append(req.Query, plan.Pair{Name: kv[1], Value: stripComment(kv[2])})
		}
	}
	for _, o := range st.Options {
		if o[0] != "retry" && o[0] != "retry-interval" {
			return native, lines
		}
	}
	switch {
	case st.Body == "":
	case st.BodyKind == "json" && json.Valid([]byte(st.Body)):
		req.Body = &plan.Body{JSON: json.RawMessage(st.Body)}
	case st.BodyKind == "oneline":
		req.Body = &plan.Body{Text: st.Body}
	case st.BodyKind == "text" && strings.Contains(st.Source, "\n```\n"):
		// A multi-line string sends its last newline too.
		req.Body = &plan.Body{Text: st.Body + "\n"}
	default:
		return native, lines
	}

	step := plan.Step{Kind: plan.KindHTTP, Name: st.What, Request: req}
	for _, c := range st.Asserts {
		step.Expect = append(step.Expect, readExpect(c.Raw))
	}
	for _, c := range st.Captures {
		step.Capture = append(step.Capture, readCapture(c.Raw))
	}
	if st.Retry != "" {
		count, err := strconv.Atoi(st.Retry)
		if err != nil {
			return native, lines
		}
		r := &plan.Retry{Count: count}
		if st.Interval != "" {
			ms, ok := parseMs(st.Interval)
			if !ok {
				return native, lines
			}
			r.IntervalMs = ms
		}
		step.Retry = r
	} else if st.Interval != "" {
		return native, lines
	}
	return step, lines
}

func parseMs(s string) (int, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	d, err := time.ParseDuration(s)
	if err != nil || d%time.Millisecond != 0 {
		return 0, false
	}
	return int(d / time.Millisecond), true
}

// Hurl predicates and the Plan IR ops they map to.
var hurlOps = map[string]string{
	"==": "equals", "contains": "contains", "startsWith": "starts_with",
	"endsWith": "ends_with", "matches": "matches", "exists": "exists",
	"<": "less_than", ">": "greater_than", "<=": "at_most", ">=": "at_least",
	"isEmpty": "is_empty",
}

// Hurl type predicates and the is_type values they map to.
var hurlTypes = map[string]string{
	"isString": "string", "isInteger": "integer", "isFloat": "float", "isNumber": "number",
	"isBoolean": "boolean", "isCollection": "collection",
}

// readExpect turns one Hurl check into an expect. What it can't type stays
// as a native expect with the line as written.
func readExpect(raw string) plan.Expect {
	native := plan.Expect{Subject: "native", Op: "native", Raw: raw}
	if mm := reResponse.FindStringSubmatch(raw); mm != nil {
		if _, err := strconv.Atoi(mm[1]); err != nil {
			return native
		}
		return plan.Expect{Subject: "status", Op: "equals", Value: json.RawMessage(mm[1])}
	}
	tk := tokens(raw)
	if len(tk) == 0 {
		return native
	}
	var e plan.Expect
	i := 1
	switch tk[0] {
	case "status":
		e.Subject = "status"
	case "body":
		e.Subject = "text"
	case "duration":
		e.Subject = "duration"
	case "header", "jsonpath":
		if len(tk) < 2 || !strings.HasPrefix(tk[1], `"`) {
			return native
		}
		arg, err := strconv.Unquote(tk[1])
		if err != nil {
			return native
		}
		if tk[0] == "header" {
			e.Subject, e.Name = "header", arg
		} else {
			e.Subject, e.Path = "json", arg
		}
		i = 2
	default:
		// An implicit header check right under the HTTP line: Name: value.
		if kv := reKeyVal.FindStringSubmatch(raw); kv != nil {
			v, _ := json.Marshal(stripComment(kv[2]))
			return plan.Expect{Subject: "header", Name: kv[1], Op: "equals", Value: v}
		}
		return native
	}
	count := false
	if i < len(tk) && tk[i] == "count" {
		if e.Subject != "json" {
			return native
		}
		count = true
		i++
	}
	if i < len(tk) && tk[i] == "not" {
		e.Not = true
		i++
	}
	if i >= len(tk) {
		return native
	}
	pred, rest := tk[i], tk[i+1:]
	switch {
	case count:
		if pred != "==" || len(rest) != 1 {
			return native
		}
		e.Op = "count"
	case pred == "!=":
		e.Op, e.Not = "equals", !e.Not
	case hurlTypes[pred] != "":
		if len(rest) != 0 {
			return native
		}
		e.Op = "is_type"
		e.Value, _ = json.Marshal(hurlTypes[pred])
		return e
	case hurlOps[pred] != "":
		e.Op = hurlOps[pred]
	default:
		return native
	}
	if e.Op == "exists" || e.Op == "is_empty" {
		if len(rest) != 0 {
			return native
		}
		return e
	}
	if len(rest) != 1 {
		return native
	}
	v, ok := hurlValue(rest[0])
	if !ok {
		return native
	}
	e.Value = v
	return e
}

// hurlValue turns a Hurl literal into JSON: strings, numbers, true, false
// and null. Templates, regexes and the rest stay native.
func hurlValue(tok string) (json.RawMessage, bool) {
	if strings.HasPrefix(tok, `"`) {
		s, err := strconv.Unquote(tok)
		if err != nil {
			return nil, false
		}
		b, _ := json.Marshal(s)
		return b, true
	}
	if tok == "true" || tok == "false" || tok == "null" {
		return json.RawMessage(tok), true
	}
	if _, err := strconv.ParseFloat(tok, 64); err == nil && json.Valid([]byte(tok)) {
		return json.RawMessage(tok), true
	}
	return nil, false
}

func readCapture(raw string) plan.Capture {
	kv := reKeyVal.FindStringSubmatch(raw)
	if kv == nil {
		return plan.Capture{Name: "capture", Subject: "native", Raw: raw}
	}
	name, query := kv[1], stripComment(kv[2])
	tk := tokens(query)
	if len(tk) == 2 && (tk[0] == "jsonpath" || tk[0] == "header") {
		if arg, err := strconv.Unquote(tk[1]); err == nil {
			if tk[0] == "jsonpath" {
				return plan.Capture{Name: name, Subject: "json", Path: arg}
			}
			return plan.Capture{Name: name, Subject: "header", Path: arg}
		}
	}
	return plan.Capture{Name: name, Subject: "native", Raw: query}
}

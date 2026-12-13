package hurl

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Plan is everything the page needs to show one folder of .hurl files.
type Plan struct {
	Title     string      `json:"title"`
	Ticket    string      `json:"ticket,omitempty"`
	Status    string      `json:"status,omitempty"`
	Note      string      `json:"note,omitempty"`
	Dir       string      `json:"dir"`
	Target    string      `json:"target,omitempty"`
	Vars      [][2]string `json:"vars,omitempty"`
	Scenarios []Scenario  `json:"scenarios"`
	Steps     int         `json:"steps"`
}

// Scenario is one .hurl file.
type Scenario struct {
	N       int    `json:"n"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	File    string `json:"file"`
	Steps   []Step `json:"steps"`
}

// Step is one Hurl entry: a request and what its response must look like.
type Step struct {
	N        int         `json:"n"`
	Line     int         `json:"line"`
	What     string      `json:"what"`
	Method   string      `json:"method"`
	URL      string      `json:"url"`
	Headers  [][2]string `json:"headers,omitempty"`
	Body     string      `json:"body,omitempty"`
	BodyKind string      `json:"bodyKind,omitempty"`
	Options  [][2]string `json:"options,omitempty"`
	Retry    string      `json:"retry,omitempty"`
	Interval string      `json:"retryInterval,omitempty"`
	Status   string      `json:"status,omitempty"`
	Asserts  []Check     `json:"asserts"`
	Captures []Capture   `json:"captures,omitempty"`
	Source   string      `json:"source"`
	// Action and Details are set instead of Method and URL for a step that
	// is not a request, such as a browser step: what it does in plain
	// words, and its parts as label and value.
	Action  string      `json:"action,omitempty"`
	Details [][2]string `json:"details,omitempty"`
}

// Check is one assert, kept both as written and in plain words.
type Check struct {
	Raw    string `json:"raw"`
	Line   int    `json:"line"`
	Target string `json:"target"`
	Op     string `json:"op"`
	Value  string `json:"value,omitempty"`
	Kind   string `json:"kind,omitempty"` // string, number, var, other
}

// Capture is a value saved for later steps.
type Capture struct {
	Name string `json:"name"`
	From string `json:"from"`
	Raw  string `json:"raw"`
}

var (
	reRequest  = regexp.MustCompile(`^([A-Z]+)\s+(\S.*)$`)
	reResponse = regexp.MustCompile(`^HTTP(?:/[0-9.]+)?\s+(\S+)\s*$`)
	reSection  = regexp.MustCompile(`^\[([A-Za-z]+)\]\s*$`)
	reKeyVal   = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)\s*:\s*(.*)$`)
	reOrder    = regexp.MustCompile(`^\d+[-_ ]+`)
)

// LoadPlan reads every .hurl file in dir, plus proofstack.json and vars.env if present.
func LoadPlan(dir string) (*Plan, error) {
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

	p := &Plan{Dir: filepath.ToSlash(dir)}
	meta, err := ReadMeta(dir)
	if err != nil {
		return nil, err
	}
	p.Title, p.Ticket, p.Status, p.Note = meta.Title, meta.Ticket, meta.Status, meta.Note
	if p.Title == "" {
		p.Title = "Test plan"
	}
	if vars, err := readVars(dir); err == nil {
		p.Vars = vars
		for _, kv := range vars {
			if kv[0] == "base_url" {
				p.Target = strings.TrimPrefix(strings.TrimPrefix(kv[1], "https://"), "http://")
			}
		}
	}

	for i, name := range files {
		sc, err := ParseFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		sc.N = i + 1
		p.Steps += len(sc.Steps)
		p.Scenarios = append(p.Scenarios, *sc)
	}
	return p, nil
}

// ParseFile reads one .hurl file into a scenario.
func ParseFile(path string) (*Scenario, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for i, l := range lines {
		if reMetaLine.MatchString(strings.TrimSpace(l)) {
			lines[i] = "#" // ids and covers are for tools, not the page; keep line numbers
		}
	}
	s := parseLines(lines)
	s.File = filepath.Base(path)
	if s.Title == "" {
		s.Title = titleFromFile(s.File)
	}
	return s, nil
}

func titleFromFile(name string) string {
	t := strings.TrimSuffix(name, ".hurl")
	t = reOrder.ReplaceAllString(t, "")
	t = strings.NewReplacer("-", " ", "_", " ").Replace(t)
	if t == "" {
		return name
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

func isRequestLine(l string) bool {
	m := reRequest.FindStringSubmatch(l)
	return m != nil && m[1] != "HTTP"
}

func parseLines(lines []string) *Scenario {
	s := &Scenario{}

	// Find where each entry starts.
	var starts []int
	inBody, depth, fence := false, 0, false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if fence {
			if strings.HasPrefix(t, "```") {
				fence = false
			}
			continue
		}
		if inBody {
			depth += jsonDepth(l)
			if depth <= 0 {
				inBody = false
			}
			continue
		}
		if strings.HasPrefix(t, "```") {
			fence = true
			continue
		}
		if (strings.HasPrefix(t, "{") || (strings.HasPrefix(t, "[") && !reSection.MatchString(t))) && len(starts) > 0 {
			depth = jsonDepth(l)
			inBody = depth > 0
			continue
		}
		if isRequestLine(l) {
			starts = append(starts, i)
		}
	}

	// Comments above the first entry: the first block names the scenario,
	// the block right above the request names the step.
	head := len(lines)
	if len(starts) > 0 {
		head = starts[0]
	}
	stepComment := commentBlockAbove(lines, head)
	blocks := commentBlocks(lines[:head-len(stepComment)])
	if len(blocks) > 0 {
		b := blocks[0]
		s.Title = stripLabel(b[0], "scenario", "title")
		if len(b) > 1 {
			s.Summary = strings.Join(b[1:], " ")
		}
		if len(blocks) > 1 && s.Summary == "" {
			s.Summary = strings.Join(blocks[1], " ")
		}
	} else if len(stepComment) > 0 && len(starts) == 0 {
		s.Title = stripLabel(stepComment[0], "scenario", "title")
	}

	for k, st := range starts {
		end := len(lines)
		if k+1 < len(starts) {
			end = starts[k+1] - len(commentBlockAbove(lines, starts[k+1]))
		}
		what := commentBlockAbove(lines, st)
		step := parseEntry(lines[st:end], st+1)
		step.N = k + 1
		step.Line = st + 1
		if len(what) > 0 {
			step.What = stripLabel(strings.Join(what, " "), "step")
		} else {
			step.What = step.Method + " " + pathOf(step.URL)
		}
		s.Steps = append(s.Steps, step)
	}
	return s
}

func stripLabel(s string, labels ...string) string {
	for _, l := range labels {
		if len(s) > len(l)+1 && strings.EqualFold(s[:len(l)], l) && s[len(l)] == ':' {
			return strings.TrimSpace(s[len(l)+1:])
		}
	}
	return s
}

// commentBlockAbove returns the comment lines directly above line i,
// with no blank line between them and the request.
func commentBlockAbove(lines []string, i int) []string {
	var out []string
	for j := i - 1; j >= 0; j-- {
		t := strings.TrimSpace(lines[j])
		if !strings.HasPrefix(t, "#") {
			break
		}
		out = append([]string{commentText(t)}, out...)
	}
	return trimEmpty(out)
}

func commentBlocks(lines []string) [][]string {
	var blocks [][]string
	var cur []string
	flush := func() {
		if c := trimEmpty(cur); len(c) > 0 {
			blocks = append(blocks, c)
		}
		cur = nil
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "#") && commentText(t) != "":
			cur = append(cur, commentText(t))
		case strings.HasPrefix(t, "#") || t == "":
			flush()
		}
	}
	flush()
	return blocks
}

func commentText(t string) string { return strings.TrimSpace(strings.TrimLeft(t, "#")) }

func trimEmpty(in []string) []string {
	var out []string
	for _, l := range in {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func pathOf(u string) string {
	if i := strings.Index(u, "}}"); strings.HasPrefix(u, "{{") && i > 0 {
		return u[i+2:]
	}
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(u, p) {
			rest := u[len(p):]
			if j := strings.Index(rest, "/"); j >= 0 {
				return rest[j:]
			}
			return "/"
		}
	}
	return u
}

// jsonDepth counts how much one line opens or closes brackets,
// skipping strings and {{variables}}.
func jsonDepth(l string) int {
	d, inStr := 0, false
	for i := 0; i < len(l); i++ {
		c := l[i]
		if inStr {
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '{' && i+1 < len(l) && l[i+1] == '{' {
			if j := strings.Index(l[i:], "}}"); j > 0 {
				i += j + 1
				continue
			}
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			d++
		case '}', ']':
			d--
		}
	}
	return d
}

func parseEntry(lines []string, base int) Step {
	st := Step{Asserts: []Check{}}
	src := append([]string(nil), lines...)
	// Drop trailing blank and comment lines from the source we show.
	for len(src) > 0 && (strings.TrimSpace(src[len(src)-1]) == "" || strings.HasPrefix(strings.TrimSpace(src[len(src)-1]), "#")) {
		src = src[:len(src)-1]
	}
	st.Source = strings.Join(src, "\n")

	m := reRequest.FindStringSubmatch(lines[0])
	st.Method, st.URL = m[1], strings.TrimSpace(m[2])

	section := ""
	inResponse := false
	var body []string
	depth, fence := 0, false
	for k, l := range lines[1:] {
		lineNo := base + 1 + k
		t := strings.TrimSpace(l)
		if fence {
			if strings.HasPrefix(t, "```") {
				fence = false
				continue
			}
			body = append(body, l)
			continue
		}
		if depth > 0 {
			body = append(body, l)
			depth += jsonDepth(l)
			continue
		}
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if mm := reResponse.FindStringSubmatch(t); mm != nil && !inResponse {
			inResponse, section = true, ""
			st.Status = mm[1]
			if mm[1] != "*" {
				st.Asserts = append(st.Asserts, Check{Raw: t, Line: lineNo, Target: "Status", Op: "equals", Value: mm[1], Kind: "number"})
			}
			continue
		}
		if mm := reSection.FindStringSubmatch(t); mm != nil {
			section = mm[1]
			continue
		}
		// The body comes after the headers and any request sections.
		if !inResponse && len(body) == 0 {
			if inner, ok := oneLineString(t); ok {
				body, st.BodyKind = append(body, inner), "oneline"
				continue
			}
			if strings.HasPrefix(t, "```") {
				fence = true
				st.BodyKind = strings.TrimSpace(strings.TrimPrefix(t, "```"))
				if st.BodyKind == "" {
					st.BodyKind = "text"
				}
				continue
			}
			if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
				body = append(body, l)
				depth = jsonDepth(l)
				st.BodyKind = "json"
				continue
			}
		}
		switch {
		case !inResponse && section == "":
			if kv := reKeyVal.FindStringSubmatch(t); kv != nil {
				st.Headers = append(st.Headers, [2]string{kv[1], kv[2]})
			} else if len(body) == 0 {
				body, st.BodyKind = append(body, l), "text"
			}
		case !inResponse && section == "Options":
			if kv := reKeyVal.FindStringSubmatch(t); kv != nil {
				st.Options = append(st.Options, [2]string{kv[1], stripComment(kv[2])})
				switch kv[1] {
				case "retry":
					st.Retry = stripComment(kv[2])
				case "retry-interval":
					st.Interval = stripComment(kv[2])
				}
			}
		case inResponse && section == "":
			if kv := reKeyVal.FindStringSubmatch(t); kv != nil {
				st.Asserts = append(st.Asserts, Check{
					Raw: t, Line: lineNo, Target: kv[1] + " header", Op: "equals",
					Value: kv[2], Kind: valueKind(kv[2]),
				})
			}
		case inResponse && section == "Captures":
			if kv := reKeyVal.FindStringSubmatch(t); kv != nil {
				q := tokens(stripComment(kv[2]))
				from := describeQuery(q)
				if len(q) > 1 && q[0] == "jsonpath" {
					from = unquote(q[1])
				}
				st.Captures = append(st.Captures, Capture{Name: kv[1], From: from, Raw: t})
			}
		case inResponse && section == "Asserts":
			c := parseAssert(t)
			c.Line = lineNo
			st.Asserts = append(st.Asserts, c)
		}
	}
	if len(body) > 0 {
		st.Body = dedent(body)
	}
	return st
}

func dedent(lines []string) string {
	return strings.TrimRight(strings.Join(lines, "\n"), "\n ")
}

func stripComment(s string) string {
	inStr := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if inStr {
				i++
			}
		case '"':
			inStr = !inStr
		case '#':
			if !inStr && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return strings.TrimSpace(s)
}

// tokens splits an assert or capture line into words, keeping quoted strings whole.
func tokens(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		switch c := s[i]; {
		case c == ' ' || c == '\t':
			i++
		case c == '"' || c == '`':
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(s) {
				j++
			}
			out = append(out, s[i:j])
			i = j
		case c == '{' && strings.HasPrefix(s[i:], "{{"):
			j := strings.Index(s[i:], "}}")
			if j < 0 {
				out = append(out, s[i:])
				return out
			}
			out = append(out, s[i:i+j+2])
			i += j + 2
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' {
				j++
			}
			out = append(out, s[i:j])
			i = j
		}
	}
	return out
}

var queriesWithArg = map[string]bool{
	"jsonpath": true, "header": true, "xpath": true, "regex": true,
	"cookie": true, "variable": true, "certificate": true,
}

var filtersWithArg = map[string]int{
	"nth": 1, "regex": 1, "jsonpath": 1, "xpath": 1, "split": 1, "replace": 2,
	"format": 1, "decode": 1, "toDate": 1,
}

var predicates = map[string]string{
	"==": "equals", "!=": "is not", ">": "is more than", ">=": "is at least",
	"<": "is less than", "<=": "is at most", "exists": "is present",
	"contains": "contains", "includes": "includes", "startsWith": "starts with",
	"endsWith": "ends with", "matches": "matches", "isString": "is text",
	"isInteger": "is a whole number", "isFloat": "is a decimal", "isNumber": "is a number",
	"isBoolean": "is true or false", "isCollection": "is a list or object",
	"isEmpty": "is empty", "isDate": "is a date", "isIsoDate": "is an ISO date",
	"isIpv4": "is an IPv4 address", "isIpv6": "is an IPv6 address", "isUuid": "is a UUID",
}

var negated = map[string]string{
	"==": "is not", "!=": "equals", "exists": "is missing", "contains": "does not contain",
	"includes": "does not include", "startsWith": "does not start with",
	"endsWith": "does not end with", "matches": "does not match", "isEmpty": "is not empty",
}

func parseAssert(line string) Check {
	raw := stripComment(line)
	tk := tokens(raw)
	c := Check{Raw: raw}
	i := 0
	if i < len(tk) && queriesWithArg[tk[i]] {
		i += 2
	} else {
		i++
	}
	if i > len(tk) {
		i = len(tk)
	}
	query := tk[:i]
	var filters []string
	not := false
	for i < len(tk) {
		w := tk[i]
		if w == "not" {
			not = true
			i++
			continue
		}
		if _, ok := predicates[w]; ok {
			break
		}
		filters = append(filters, w)
		i += 1 + filtersWithArg[w]
		if filtersWithArg[w] > 0 && i <= len(tk) {
			filters = append(filters, tk[i-filtersWithArg[w]:i]...)
		}
	}
	c.Target = describeQuery(append(append([]string{}, query...), filters...))
	if i < len(tk) {
		pred := tk[i]
		if not {
			if n, ok := negated[pred]; ok {
				c.Op = n
			} else {
				c.Op = "not " + predicates[pred]
			}
		} else {
			c.Op = predicates[pred]
		}
		if i+1 < len(tk) {
			c.Value = strings.Join(tk[i+1:], " ")
			c.Kind = valueKind(c.Value)
		}
	}
	if c.Op == "" {
		c.Op = "is checked"
	}
	return c
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '`' && s[len(s)-1] == '`') {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	return s
}

// describeQuery turns a Hurl query (and filters) into a short name.
func describeQuery(q []string) string {
	if len(q) == 0 {
		return ""
	}
	var base string
	rest := q[1:]
	switch q[0] {
	case "status":
		base = "Status"
	case "body":
		base = "Body"
	case "duration":
		base = "Response time"
	case "url":
		base = "Final URL"
	case "version":
		base = "HTTP version"
	case "bytes", "sha256", "md5":
		base = "Body " + q[0]
	case "jsonpath":
		if len(q) > 1 {
			p := unquote(q[1])
			p = strings.TrimPrefix(strings.TrimPrefix(p, "$."), "$")
			if p == "" {
				p = "body"
			}
			base, rest = p, q[2:]
		}
	case "header":
		if len(q) > 1 {
			base, rest = unquote(q[1])+" header", q[2:]
		}
	case "cookie":
		if len(q) > 1 {
			base, rest = unquote(q[1])+" cookie", q[2:]
		}
	case "variable":
		if len(q) > 1 {
			base, rest = unquote(q[1]), q[2:]
		}
	case "regex", "xpath", "certificate":
		if len(q) > 1 {
			base, rest = q[0]+" "+q[1], q[2:]
		}
	default:
		base = strings.Join(q, " ")
		rest = nil
	}
	for k := 0; k < len(rest); k++ {
		switch rest[k] {
		case "count":
			base = "number of " + base
		case "nth":
			if k+1 < len(rest) {
				base = base + "[" + rest[k+1] + "]"
				k++
			}
		default:
			base = base + " · " + rest[k]
		}
	}
	return base
}

func valueKind(v string) string {
	switch {
	case strings.HasPrefix(v, "{{"):
		return "var"
	case strings.HasPrefix(v, "\""), strings.HasPrefix(v, "`"):
		if strings.Contains(v, "{{") {
			return "var"
		}
		return "string"
	case v == "true" || v == "false" || v == "null":
		return "other"
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return "number"
	}
	return "other"
}

// oneLineString is the text of a Hurl one-line string body: `text`, with
// its escapes undone.
func oneLineString(t string) (string, bool) {
	if len(t) < 2 || t[0] != '`' || t[len(t)-1] != '`' || strings.HasPrefix(t, "```") {
		return "", false
	}
	var out strings.Builder
	inner := t[1 : len(t)-1]
	for i := 0; i < len(inner); i++ {
		switch c := inner[i]; c {
		case '`':
			return "", false
		case '\\':
			if i+1 == len(inner) {
				return "", false
			}
			i++
			e, ok := oneLineEscapes[inner[i]]
			if !ok {
				return "", false
			}
			out.WriteByte(e)
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), true
}

// oneLineEscapes are the escapes a Hurl one-line string can hold, and what
// each sends.
var oneLineEscapes = map[byte]byte{'\\': '\\', '`': '`', '"': '"', '#': '#', 'n': '\n', 'r': '\r', 't': '\t', 'b': '\b', 'f': '\f'}

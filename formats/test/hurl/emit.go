package hurl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// Emit turns a plan into one .hurl file per scenario, plus proofstack.json.
// A scenario with anything Hurl can't express gets no file; its gaps say why.
func Emit(p *plan.Plan) ([]File, []Gap) {
	var files []File
	var gaps []Gap
	used := map[string]bool{}
	for i, sc := range p.Scenarios {
		data, g := emitScenario(sc)
		if len(g) > 0 {
			gaps = append(gaps, g...)
			continue
		}
		name := fileName(sc, i+1, used)
		used[name] = true
		files = append(files, File{Name: name, Data: data})
	}
	m := plan.MetaOf(p)
	meta, _ := json.MarshalIndent(m, "", "  ")
	files = append(files, File{Name: MetaFile, Data: append(meta, '\n')})
	return files, gaps
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

// fileName keeps the file a scenario came from, so a round trip writes the
// same names, and otherwise numbers and slugs the title.
func fileName(sc plan.Scenario, n int, used map[string]bool) string {
	if sc.Source != nil {
		f := sc.Source.File
		if f == filepath.Base(f) && strings.HasSuffix(f, ".hurl") && !used[f] {
			return f
		}
	}
	slug := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(sc.Title), "-"), "-")
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "-")
	}
	if slug == "" {
		slug = "scenario"
	}
	name := fmt.Sprintf("%02d-%s.hurl", n, slug)
	for k := 2; used[name]; k++ {
		name = fmt.Sprintf("%02d-%s-%d.hurl", n, slug, k)
	}
	return name
}

func metaComment(kind, id string, covers []string, critical bool) string {
	s := "# @" + kind + " " + id
	if len(covers) > 0 {
		s += " covers=" + strings.Join(covers, ",")
	}
	if critical {
		s += " critical"
	}
	return s + "\n"
}

func oneLine(s string) bool { return !strings.ContainsAny(s, "\r\n") }

// oneLineEscaper escapes text for a Hurl one-line string, which reads a
// backslash as the start of an escape.
var oneLineEscaper = strings.NewReplacer(`\`, `\\`, "`", "\\`")

func emitScenario(sc plan.Scenario) ([]byte, []Gap) {
	var b bytes.Buffer
	var gaps []Gap
	gap := func(step, msg string) { gaps = append(gaps, Gap{Scenario: sc.ID, Step: step, Message: msg}) }

	b.WriteString(metaComment("scenario", sc.ID, sc.Covers, sc.Critical))
	if !oneLine(sc.Title) || !oneLine(sc.Summary) {
		gap("", "the title and summary must each be one line")
	}
	b.WriteString("# " + sc.Title + "\n")
	if sc.Summary != "" {
		b.WriteString("#\n# " + sc.Summary + "\n")
	}
	for _, st := range sc.Steps {
		b.WriteString("\n")
		b.WriteString(metaComment("step", st.ID, st.Covers, st.Critical))
		if !oneLine(st.Name) {
			gap(st.ID, "the step name must be one line")
		}
		b.WriteString("# " + st.Name + "\n")
		switch st.Kind {
		case plan.KindHTTP:
			for _, msg := range emitHTTP(&b, st) {
				gap(st.ID, msg)
			}
		case plan.KindSQL, plan.KindSeed, plan.KindData, plan.KindLive, plan.KindSpeed:
			for _, msg := range emitSQL(&b, st) {
				gap(st.ID, msg)
			}
		case plan.KindNative:
			if st.Native == nil || st.Native.Format != "hurl" {
				gap(st.ID, "native code for another format can't run in Hurl")
				continue
			}
			b.WriteString(strings.TrimRight(st.Native.Code, "\n") + "\n")
		default:
			gap(st.ID, fmt.Sprintf("Hurl only runs HTTP requests, so a %s step can't be written", st.Kind))
		}
	}
	return b.Bytes(), gaps
}

func emitHTTP(b *bytes.Buffer, st plan.Step) []string {
	var gaps []string
	r := st.Request
	if r == nil {
		return []string{"an http step needs a request"}
	}
	if strings.ContainsAny(r.Method+r.URL, " \r\n") || r.Method == "" {
		gaps = append(gaps, "the method and URL must be one word each")
	}
	b.WriteString(r.Method + " " + r.URL + "\n")
	for _, h := range r.Headers {
		if !oneLine(h.Name+h.Value) || strings.ContainsAny(h.Name, ": ") {
			gaps = append(gaps, fmt.Sprintf("header %q can't be written on one line", h.Name))
		}
		b.WriteString(h.Name + ": " + h.Value + "\n")
	}
	if len(r.Query) > 0 {
		b.WriteString("[Query]\n")
		for _, q := range r.Query {
			if !oneLine(q.Name+q.Value) || strings.ContainsAny(q.Name, ": ") {
				gaps = append(gaps, fmt.Sprintf("query parameter %q can't be written on one line", q.Name))
			}
			b.WriteString(q.Name + ": " + q.Value + "\n")
		}
	}
	if st.Retry != nil {
		b.WriteString("[Options]\n")
		fmt.Fprintf(b, "retry: %d\n", st.Retry.Count)
		if st.Retry.IntervalMs > 0 {
			fmt.Fprintf(b, "retry-interval: %dms\n", st.Retry.IntervalMs)
		}
	}
	if r.Body != nil {
		switch {
		case len(r.Body.JSON) > 0:
			var out bytes.Buffer
			if err := json.Indent(&out, r.Body.JSON, "", "  "); err != nil {
				gaps = append(gaps, "the JSON body is not valid JSON")
			}
			b.Write(out.Bytes())
			b.WriteString("\n")
		case r.Body.Text != "":
			text := r.Body.Text
			switch {
			case oneLine(text):
				b.WriteString("`" + oneLineEscaper.Replace(text) + "`\n")
			case strings.HasPrefix(text, "```") || strings.Contains(text, "\n```"):
				gaps = append(gaps, "a multi-line text body can't have a line that starts with ```")
			case strings.HasSuffix(text, "\n"):
				// A multi-line string sends a newline after its last line.
				b.WriteString("```\n" + strings.TrimSuffix(text, "\n") + "\n```\n")
			default:
				gaps = append(gaps, "Hurl ends a multi-line text body with a newline, so this one must end with one too")
			}
		}
	}

	expects := st.Expect
	status := "*"
	if len(expects) > 0 && expects[0].Subject == "status" && expects[0].Op == "equals" && !expects[0].Not && isInt(expects[0].Value) {
		status, expects = string(expects[0].Value), expects[1:]
	}
	b.WriteString("HTTP " + status + "\n")
	if len(st.Capture) > 0 {
		b.WriteString("[Captures]\n")
		for _, c := range st.Capture {
			line, err := captureLine(c)
			if err != "" {
				gaps = append(gaps, err)
			}
			b.WriteString(line + "\n")
		}
	}
	if len(expects) > 0 {
		b.WriteString("[Asserts]\n")
		for _, e := range expects {
			line, err := expectLine(e)
			if err != "" {
				gaps = append(gaps, err)
			}
			b.WriteString(line + "\n")
		}
	}
	return gaps
}

func isInt(v json.RawMessage) bool {
	var n int
	return json.Unmarshal(v, &n) == nil && !bytes.ContainsAny(v, ".eE")
}

func captureLine(c plan.Capture) (string, string) {
	switch c.Subject {
	case "json":
		return c.Name + ": jsonpath " + hurlString(c.Path), ""
	case "header":
		return c.Name + ": header " + hurlString(c.Path), ""
	case "native":
		return c.Name + ": " + c.Raw, ""
	}
	return "", fmt.Sprintf("capture %s: Hurl can't capture from %s", c.Name, c.Subject)
}

var opPredicates = map[string]string{}

func init() {
	for k, v := range hurlOps {
		opPredicates[v] = k
	}
}

func expectLine(e plan.Expect) (string, string) {
	if e.Subject == "native" || e.Op == "native" {
		if !oneLine(e.Raw) {
			return "", "a native check must be one line"
		}
		return e.Raw, ""
	}
	var query string
	switch e.Subject {
	case "status":
		query = "status"
	case "header":
		query = "header " + hurlString(e.Name)
	case "json":
		query = "jsonpath " + hurlString(e.Path)
	case "text":
		query = "body"
	case "duration":
		query = "duration"
	default:
		return "", fmt.Sprintf("Hurl can't check %s", e.Subject)
	}
	not := ""
	if e.Not {
		not = "not "
	}
	switch e.Op {
	case "count":
		if e.Subject != "json" || e.Not {
			return "", "Hurl can only count JSON matches"
		}
		return query + " count == " + string(e.Value), ""
	case "is_type":
		var t string
		_ = json.Unmarshal(e.Value, &t)
		for pred, name := range hurlTypes {
			if name == t {
				return query + " " + not + pred, ""
			}
		}
		return "", fmt.Sprintf("Hurl has no check for type %q", t)
	case "exists", "is_empty":
		return query + " " + not + opPredicates[e.Op], ""
	}
	pred, ok := opPredicates[e.Op]
	if !ok {
		return "", fmt.Sprintf("Hurl has no %s check", e.Op)
	}
	if e.Op == "equals" && e.Not {
		pred, not = "!=", ""
	}
	v, ok := literal(e.Value)
	if !ok {
		return "", fmt.Sprintf("Hurl can't compare with %s", string(e.Value))
	}
	return query + " " + not + pred + " " + v, ""
}

// literal writes a JSON scalar as a Hurl value.
func literal(v json.RawMessage) (string, bool) {
	var x any
	if err := json.Unmarshal(v, &x); err != nil {
		return "", false
	}
	switch t := x.(type) {
	case string:
		return hurlString(t), true
	case float64, bool, nil:
		return string(bytes.TrimSpace(v)), true
	}
	return "", false
}

// hurlString quotes s the way Hurl reads it back.
func hurlString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	return `"` + r.Replace(s) + `"`
}

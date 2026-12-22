// Package curl is the curl back end: it writes a plan as bash scripts that
// call curl and check responses with jq, reads those scripts back into Plan
// IR, and runs them into Run IR.
package curl

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// Runtime is the file every script sources. Emit writes it next to them.
const Runtime = "proofstack.sh"

//go:embed proofstack.sh
var runtime []byte

// Emit turns a plan into one script per scenario, plus the runtime and
// proofstack.json. A scenario with anything curl can't express gets no
// script; its gaps say why.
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
		files = append(files, File{Name: name, Data: data, Exec: true})
	}
	files = append(files, File{Name: Runtime, Data: runtime})
	meta, _ := json.MarshalIndent(plan.MetaOf(p), "", "  ")
	files = append(files, File{Name: plan.MetaFile, Data: append(meta, '\n')})
	return files, gaps
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

// fileName keeps the name of the file a scenario came from, with .sh, so
// Hurl and curl folders line up; otherwise it numbers and slugs the title.
func fileName(sc plan.Scenario, n int, used map[string]bool) string {
	if sc.Source != nil {
		f := sc.Source.File
		if ext := filepath.Ext(f); f == filepath.Base(f) && ext != "" {
			if name := strings.TrimSuffix(f, ext) + ".sh"; !used[name] && name != Runtime {
				return name
			}
		}
	}
	slug := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(sc.Title), "-"), "-")
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "-")
	}
	if slug == "" {
		slug = "scenario"
	}
	name := fmt.Sprintf("%02d-%s.sh", n, slug)
	for k := 2; used[name]; k++ {
		name = fmt.Sprintf("%02d-%s-%d.sh", n, slug, k)
	}
	return name
}

const header = `#!/usr/bin/env bash
# Proofstack curl test, written by ` + "`proofstack emit --to curl`" + `.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: ` + "`proofstack read`" + ` refuses a changed script.
`

// planLine is a "# plan:" comment holding v as one line of JSON.
func planLine(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return "# plan: " + b.String()
}

func oneLine(s string) bool { return !strings.ContainsAny(s, "\r\n") }

// emitScenario writes one scenario's script. Sources are left out of the
// "# plan:" lines; reading sets them to where each step is in the script.
func emitScenario(sc plan.Scenario) ([]byte, []Gap) {
	var b bytes.Buffer
	var gaps []Gap
	gap := func(step, msg string) { gaps = append(gaps, Gap{Scenario: sc.ID, Step: step, Message: msg}) }

	head := sc
	head.Steps, head.Source = nil, nil
	if !oneLine(sc.ID + sc.Title) {
		gap("", "the id and title must each be one line")
	}
	b.WriteString(header)
	fmt.Fprintf(&b, "\n# scenario: %s %s\n%s", sc.ID, sc.Title, planLine(head))
	b.WriteString(`source "$(dirname "${BASH_SOURCE[0]}")/` + Runtime + "\"\n")

	index := map[string]int{}
	kinds := map[string]string{} // step id to the kind of response it gets
	var runs []string
	for i, st := range sc.Steps {
		n := i + 1
		index[st.ID] = n
		kinds[st.ID] = st.Kind
		if st.Kind == plan.KindWait && st.Wait != nil {
			kinds[st.ID] = kinds[st.Wait.Step]
		}
		if !oneLine(st.ID + st.Name) {
			gap(st.ID, "the step id and name must each be one line")
		}
		body := st
		body.Source = nil
		fmt.Fprintf(&b, "\n# step: %s %s\n%s", st.ID, st.Name, planLine(body))
		fmt.Fprintf(&b, "step_%d() {\n", n)
		retries, interval := 0, 0
		if st.Retry != nil {
			retries, interval = st.Retry.Count, st.Retry.IntervalMs
			if interval <= 0 {
				interval = 1000 // Hurl's default, so both back ends wait alike
			}
		}
		if plan.Own(st.Kind) {
			// Proofstack runs a sql, seed, data, live or speed step itself, between the other
			// steps (see sqlrun.Interleave), so the script only names it.
			if st.Kind == plan.KindSQL && st.SQL == nil {
				gap(st.ID, "a sql step needs sql")
			}
			if st.Kind == plan.KindSeed && st.Seed == nil {
				gap(st.ID, "a seed step needs seed")
			}
			if st.Kind == plan.KindData && st.Data == nil {
				gap(st.ID, "a data step needs data")
			}
			if st.Kind == plan.KindLive && st.Live == nil {
				gap(st.ID, "a live step needs live")
			}
			if st.Kind == plan.KindSpeed && st.Speed == nil {
				gap(st.ID, "a speed step needs speed")
			}
			fmt.Fprintf(&b, "\techo \"a %s step runs only under proofstack run\" >&2\n\treturn 1\n}\n", st.Kind)
			runs = append(runs, fmt.Sprintf("ps_run step_%d %s 0 0 || exit 1", n, quote(st.ID)))
			continue
		}
		switch st.Kind {
		case plan.KindHTTP:
			if st.Request == nil {
				gap(st.ID, "an HTTP step needs a request")
				break
			}
			for _, msg := range writeRequest(&b, st) {
				gap(st.ID, msg)
			}
			if len(st.Expect) > 0 {
				b.WriteString("\t[ \"${1:-}\" != request ] || return 0\n")
			}
		case plan.KindCLI:
			if st.CLI == nil || st.CLI.Command == "" {
				gap(st.ID, "a cli step needs a command")
				break
			}
			for _, msg := range writeCLI(&b, st) {
				gap(st.ID, msg)
			}
			if len(st.Expect) > 0 {
				b.WriteString("\t[ \"${1:-}\" != request ] || return 0\n")
			}
		case plan.KindWait:
			if st.Wait == nil {
				gap(st.ID, "a wait step needs the step it repeats")
				break
			}
			target, ok := index[st.Wait.Step]
			if !ok || target == n {
				gap(st.ID, "a wait must repeat an earlier step")
				break
			}
			fmt.Fprintf(&b, "\tstep_%d request\n", target)
			interval = st.Wait.IntervalMs
			if interval <= 0 {
				interval = 1000
			}
			retries = max(st.Wait.TimeoutMs/interval-1, 0)
		case plan.KindNative:
			if st.Native == nil || st.Native.Format != "curl" {
				gap(st.ID, "native code for another format can't run in curl")
				break
			}
			for _, l := range strings.Split(strings.TrimRight(st.Native.Code, "\n"), "\n") {
				b.WriteString("\t" + l + "\n")
			}
		default:
			gap(st.ID, fmt.Sprintf("the curl back end runs HTTP requests and commands, so a %s step can't be written", st.Kind))
		}
		for _, e := range st.Expect {
			line, msg := expectLine(e)
			if msg == "" && !subjectFits(kinds[st.ID], e.Subject) {
				msg = fmt.Sprintf("a %s step has no %s to check", kinds[st.ID], e.Subject)
			}
			if msg != "" {
				gap(st.ID, msg)
				continue
			}
			b.WriteString("\t" + line + "\n")
		}
		b.WriteString("}\n")
		runs = append(runs, fmt.Sprintf("ps_run step_%d %s %d %d || exit 1", n, quote(st.ID), retries, interval))
	}
	b.WriteString("\n" + strings.Join(runs, "\n") + "\n")
	return b.Bytes(), gaps
}

// writeRequest writes the ps_request call and the captures.
func writeRequest(b *bytes.Buffer, st plan.Step) []string {
	var gaps []string
	r := st.Request
	args := []string{"ps_request " + quote(strings.ToUpper(r.Method)) + " " + quote(r.URL)}
	hasType := false
	for _, h := range r.Headers {
		hasType = hasType || strings.EqualFold(h.Name, "Content-Type")
		args = append(args, "--header "+quote(h.Name+": "+h.Value))
	}
	for _, q := range r.Query {
		args = append(args, "--query "+quote(q.Name+"="+q.Value))
	}
	if r.Body != nil {
		switch {
		case len(r.Body.JSON) > 0:
			var c bytes.Buffer
			if err := json.Compact(&c, r.Body.JSON); err != nil {
				gaps = append(gaps, "the JSON body is not valid JSON")
			}
			if !hasType {
				args = append(args, "--header "+quote("Content-Type: application/json"))
			}
			args = append(args, "--json "+quote(c.String()))
		case r.Body.Text != "":
			args = append(args, "--data "+quote(r.Body.Text))
		}
	}
	b.WriteString("\t" + strings.Join(args, " \\\n\t\t") + "\n")
	return append(gaps, writeCaptures(b, st, "header", "status", "text")...)
}

// writeCLI writes the ps_cli call and the captures.
func writeCLI(b *bytes.Buffer, st plan.Step) []string {
	c := st.CLI
	args := []string{"ps_cli " + quote(c.Command)}
	for _, a := range c.Args {
		args = append(args, "--arg "+quote(a))
	}
	var gaps []string
	for _, e := range c.Env {
		if !reEnvName.MatchString(e.Name) {
			gaps = append(gaps, fmt.Sprintf("%q is not a variable name a command can be given", e.Name))
			continue
		}
		args = append(args, "--env "+quote(e.Name+"="+e.Value))
	}
	if c.Dir != "" {
		args = append(args, "--dir "+quote(c.Dir))
	}
	b.WriteString("\t" + strings.Join(args, " \\\n\t\t") + "\n")
	return append(gaps, writeCaptures(b, st, "exit_code", "stdout", "stderr", "text")...)
}

// subjectFits says whether a step of a kind has the subject to check: an
// HTTP step has a status and headers, a command an exit code and output.
// text and json read the body or stdout; native code checks anything.
func subjectFits(kind, subject string) bool {
	switch kind {
	case plan.KindHTTP:
		return !slices.Contains([]string{"exit_code", "stdout", "stderr"}, subject)
	case plan.KindCLI:
		return !slices.Contains([]string{"status", "header"}, subject)
	}
	return true
}

var reEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// writeCaptures writes a step's ps_capture calls. json and duration work
// for every step; the other subjects are the ones this kind of step has.
func writeCaptures(b *bytes.Buffer, st plan.Step, subjects ...string) []string {
	var gaps []string
	for _, c := range st.Capture {
		arg, ok := c.Path, slices.Contains(subjects, c.Subject) || c.Subject == "duration"
		if c.Subject == "json" {
			arg, ok = jqPath(c.Path)
		}
		if !ok {
			gaps = append(gaps, fmt.Sprintf("curl can't capture %s from %s %s", c.Name, c.Subject, c.Path))
			continue
		}
		fmt.Fprintf(b, "\tps_capture %s %s %s\n", quote(c.Name), c.Subject, quote(arg))
	}
	return gaps
}

var knownOps = map[string]bool{
	"equals": true, "contains": true, "matches": true, "exists": true, "count": true,
	"less_than": true, "greater_than": true, "at_least": true, "at_most": true,
	"starts_with": true, "ends_with": true, "is_type": true, "is_empty": true,
}

var knownTypes = map[string]bool{
	"string": true, "integer": true, "float": true, "number": true, "boolean": true,
	"collection": true, "array": true, "object": true, "null": true,
}

// expectLine is the ps_expect call for one check, or why there can't be one.
func expectLine(e plan.Expect) (string, string) {
	arg := ""
	switch e.Subject {
	case "status", "text", "duration", "exit_code", "stdout", "stderr":
	case "header":
		arg = e.Name
	case "json":
		var ok bool
		if arg, ok = jqPath(e.Path); !ok {
			return "", fmt.Sprintf("curl can't follow the JSONPath %s", e.Path)
		}
	default:
		return "", fmt.Sprintf("curl can't check %s", e.Subject)
	}
	if !knownOps[e.Op] {
		return "", fmt.Sprintf("curl has no %s check", e.Op)
	}
	if e.Op == "is_type" {
		var t string
		if json.Unmarshal(e.Value, &t) != nil || !knownTypes[t] {
			return "", fmt.Sprintf("curl has no check for type %s", e.Value)
		}
	}
	parts := []string{"ps_expect"}
	if e.Not {
		parts = append(parts, "--not")
	}
	parts = append(parts, e.Subject, quote(arg), e.Op)
	if len(e.Value) > 0 {
		var c bytes.Buffer
		if err := json.Compact(&c, e.Value); err != nil {
			return "", "the check's value is not valid JSON"
		}
		parts = append(parts, quote(c.String()))
	}
	return strings.Join(parts, " "), ""
}

var (
	reName    = regexp.MustCompile(`^\.([A-Za-z_][A-Za-z0-9_-]*)`)
	reKey     = regexp.MustCompile(`^\[\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")\s*\]`)
	reIndex   = regexp.MustCompile(`^\[\s*(-?\d+)\s*\]`)
	reAll     = regexp.MustCompile(`^(?:\[\s*\*\s*\]|\.\*)`)
	reJQIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// jqPath turns a simple JSONPath ($, .name, ['name'], [0], [*]) into a jq
// filter. Filters, slices and deep scans (..) aren't simple, so ok is false.
func jqPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(path), "$")
	if !ok {
		return "", false
	}
	out, all := "", false
	step := func(s string) {
		if out == "" {
			out = "."
		}
		out += s
	}
	for rest != "" {
		if m := reAll.FindStringSubmatch(rest); m != nil {
			step("[]?")
			all, rest = true, rest[len(m[0]):]
		} else if m := reName.FindStringSubmatch(rest); m != nil {
			if reJQIdent.MatchString(m[1]) {
				out += "." + m[1]
			} else {
				step("[" + jqString(m[1]) + "]")
			}
			rest = rest[len(m[0]):]
		} else if m := reKey.FindStringSubmatch(rest); m != nil {
			key := m[1] + m[2]
			key = strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\\`, `\`).Replace(key)
			step("[" + jqString(key) + "]")
			rest = rest[len(m[0]):]
		} else if m := reIndex.FindStringSubmatch(rest); m != nil {
			step("[" + m[1] + "]")
			rest = rest[len(m[0]):]
		} else {
			return "", false
		}
	}
	if out == "" {
		out = "."
	}
	if all {
		out = "[" + out + "]"
	}
	return out, true
}

// quote is s as one single-quoted shell word.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// jqString writes s as a jq string literal. JSON strings are jq strings;
// Go's own quoting can produce escapes like \x01 that jq rejects.
func jqString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

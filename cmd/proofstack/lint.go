package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
)

// Lint levels. An error makes lint exit 1; a warning doesn't.
const (
	levelError   = "error"
	levelWarning = "warning"
)

// finding is one thing lint reports, with what to do about it.
type finding struct {
	Level   string `json:"level"`
	Check   string `json:"check"`
	ID      string `json:"id,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type lintDoc struct {
	Dir      string    `json:"dir"`
	Format   string    `json:"format"`
	Checked  []string  `json:"checked_against"` // formats whose caps were checked
	Errors   int       `json:"errors"`
	Warnings int       `json:"warnings"`
	Findings []finding `json:"findings"`
}

// credentialHeader matches request headers that carry credentials.
var credentialHeader = regexp.MustCompile(`(?i)^(authorization|proxy-authorization|cookie|x-api-key|api-key|x-auth-token)$`)

// literalCredential says a header's credential is written in the test.
func literalCredential(h plan.Pair) bool {
	return credentialHeader.MatchString(h.Name) && h.Value != "" && !strings.Contains(h.Value, "{{")
}

// lint checks a test folder for what makes the loop break later: ids the
// pages and runs can't point at, secrets written into files, and steps a
// format can't run.
func (a *app) lint(args []string) error {
	fs := newFlags("lint")
	var to stringList
	fs.Var(&to, "to", "also check the tests can be written in this test format (repeatable)")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir, err := oneDir(pos, false)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return a.lintPlanFile(dir)
	}
	l, err := loadLoop(dir, "")
	if err != nil {
		return err
	}
	if l.plan == nil {
		return badInput("write the tests first: proofstack emit PLAN.json -o "+quoteDir(dir), "%s holds no tests", dir)
	}
	format, err := folderFormat(dir)
	if err != nil {
		return err
	}
	d := lintDoc{Dir: dir, Format: format, Findings: []finding{}}
	d.Findings = append(d.Findings, lintIDs(dir, l)...)
	d.Findings = append(d.Findings, lintSecrets(dir, l.plan)...)
	for _, f := range append([]string{format}, to...) {
		if contains(d.Checked, f) {
			continue
		}
		b, err := testFormat(f)
		if err != nil {
			return err
		}
		d.Checked = append(d.Checked, f)
		d.Findings = append(d.Findings, lintCaps(f, b.Caps(), l.plan)...)
	}
	if curl.IsSourceOnly(dir) {
		pointAtSource(dir, d.Findings)
	}
	sort.SliceStable(d.Findings, func(i, j int) bool {
		return d.Findings[i].Level == levelError && d.Findings[j].Level != levelError
	})
	for _, f := range d.Findings {
		if f.Level == levelError {
			d.Errors++
		} else {
			d.Warnings++
		}
	}
	err = a.result(d, func(w io.Writer) { printLint(w, d) })
	if err == nil && d.Errors > 0 {
		return done(1)
	}
	return err
}

// lintPlanFile checks a Plan IR file before its tests are written: its
// shape, and the setup blocks it uses (HONEY-184), each problem with its
// line in the file.
func (a *app) lintPlanFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := lintDoc{Dir: path, Format: "plan", Checked: []string{"plan"}, Findings: []finding{}}
	errs, err := core.Validate(b)
	if err != nil {
		return badInput("give a Plan IR file; proofstack schema plan prints its shape", "%s: %v", path, err)
	}
	lines := plan.Lines(b)
	for _, e := range errs {
		check := "plan"
		if strings.Contains(e.Message, "block") {
			check = "setup-block"
		}
		d.Findings = append(d.Findings, finding{Level: levelError, Check: check, File: path, Line: plan.LineOf(lines, e.Path), Message: e.Path + ": " + e.Message, Fix: e.Fix})
	}
	d.Errors = len(d.Findings)
	err = a.result(d, func(w io.Writer) { printLint(w, d) })
	if err == nil && d.Errors > 0 {
		return done(1)
	}
	return err
}

func printLint(w io.Writer, d lintDoc) {
	if len(d.Findings) == 0 {
		fmt.Fprintf(w, "%s: no problems (checked against %s)\n", d.Dir, strings.Join(d.Checked, ", "))
		return
	}
	for _, f := range d.Findings {
		where := f.File
		if where != "" && f.Line > 0 {
			where = fmt.Sprintf("%s:%d", where, f.Line)
		}
		if where != "" {
			where += ": "
		}
		fmt.Fprintf(w, "%s %s%s\n  fix: %s\n", f.Level, where, f.Message, f.Fix)
	}
	fmt.Fprintf(w, "%s, %s\n", plural(d.Errors, "error"), plural(d.Warnings, "warning"))
}

// pointAtSource moves findings about a script that a source-only folder
// makes to the file someone can fix: its plan, where the id is given.
func pointAtSource(dir string, fs []finding) {
	b, _ := os.ReadFile(filepath.Join(dir, curl.SourceFile))
	lines := strings.Split(string(b), "\n")
	for i, f := range fs {
		id := regexp.MustCompile(`"id":\s*"` + regexp.QuoteMeta(f.ID) + `"`)
		if filepath.Ext(f.File) != ".sh" {
			continue
		}
		fs[i].File = curl.SourceFile
		fs[i].Line = 1 + slices.IndexFunc(lines, id.MatchString)
	}
}

// lintIDs checks every scenario and step has its own id written in its
// file, every scenario says what it covers, and what it covers exists.
func lintIDs(dir string, l *loop) []finding {
	var out []finding
	texts := map[string]string{}
	written := func(src *plan.Source, id string) bool {
		if src == nil || src.File == "" {
			return true // nothing to check against
		}
		t, ok := texts[src.File]
		if !ok {
			b, err := os.ReadFile(filepath.Join(dir, src.File))
			if err != nil && curl.IsSourceOnly(dir) {
				b, _ = os.ReadFile(filepath.Join(dir, curl.SourceFile))
			}
			t = string(b)
			texts[src.File] = t
		}
		return hasID(t, id)
	}
	reqs := map[string]bool{}
	if l.spec != nil {
		for _, r := range l.spec.Requirements {
			reqs[r.ID] = true
		}
	}
	seen := map[string]bool{}
	for _, sc := range l.plan.Scenarios {
		file, line := at(sc.Source)
		switch {
		case seen[sc.ID]:
			out = append(out, finding{Level: levelError, Check: "duplicate-id", ID: sc.ID, File: file, Line: line,
				Message: fmt.Sprintf("scenario id %s is used more than once", sc.ID),
				Fix:     "give each scenario its own id; runs and pages find scenarios by id"})
		case !written(sc.Source, sc.ID):
			out = append(out, finding{Level: levelError, Check: "missing-id", ID: sc.ID, File: file, Line: line,
				Message: fmt.Sprintf("scenario %q has no id in its file, so it was numbered %s, which moves when files change", sc.Title, sc.ID),
				Fix:     "write the id in the file, such as a # @scenario SC-1 covers=REQ-1 line in Hurl"})
		}
		seen[sc.ID] = true
		if len(sc.Covers) == 0 {
			out = append(out, finding{Level: levelWarning, Check: "no-covers", ID: sc.ID, File: file, Line: line,
				Message: fmt.Sprintf("scenario %s doesn't say which requirement it covers", sc.ID),
				Fix:     "add the requirement ids it covers (in Hurl, covers=REQ-1 on its @scenario line)"})
		}
		for _, r := range sc.Covers {
			if l.spec != nil && !reqs[r] {
				out = append(out, finding{Level: levelError, Check: "unknown-requirement", ID: sc.ID, File: file, Line: line,
					Message: fmt.Sprintf("scenario %s covers %s, which isn't in %s", sc.ID, r, l.specPath),
					Fix:     "fix the id, or add the requirement to the spec"})
			}
		}
		for _, st := range sc.Steps {
			file, line := at(st.Source)
			switch {
			case seen[st.ID]:
				out = append(out, finding{Level: levelError, Check: "duplicate-id", ID: st.ID, File: file, Line: line,
					Message: fmt.Sprintf("step id %s is used more than once", st.ID),
					Fix:     "give each step its own id"})
			case !written(st.Source, st.ID):
				out = append(out, finding{Level: levelError, Check: "missing-id", ID: st.ID, File: file, Line: line,
					Message: fmt.Sprintf("step %q has no id in its file, so it was numbered %s", st.Name, st.ID),
					Fix:     "write the id in the file, such as a # @step SC-1.1 line in Hurl"})
			}
			seen[st.ID] = true
		}
	}
	return out
}

// lintSecrets looks for secret values written into the folder's files.
func lintSecrets(dir string, p *plan.Plan) []finding {
	var out []finding
	secret := map[string]bool{}
	for _, v := range p.Vars {
		secret[v.Name] = v.Secret || run.SecretName(v.Name)
		if secret[v.Name] && v.Value != "" {
			out = append(out, finding{Level: levelError, Check: "secret-in-config", ID: v.Name, File: plan.MetaFile,
				Message: fmt.Sprintf("variable %s is secret, but %s gives its value", v.Name, plan.MetaFile),
				Fix:     fmt.Sprintf("remove the value and pass it as PROOFSTACK_VAR_%s in the environment", v.Name)})
		}
	}
	if vf := plan.VarsFile(dir); vf != "" {
		kv, err := plan.ReadVarsFile(vf)
		if err == nil {
			for _, x := range kv {
				isSecret, listed := secret[x[0]]
				if !listed {
					isSecret = run.SecretName(x[0])
				}
				if isSecret && x[1] != "" {
					out = append(out, finding{Level: levelWarning, Check: "secret-in-vars", ID: x[0], File: filepath.Base(vf),
						Message: fmt.Sprintf("%s holds a value for %s, which looks secret", filepath.Base(vf), x[0]),
						Fix: fmt.Sprintf("keep %s out of git, or pass the value as PROOFSTACK_VAR_%s; a throwaway local value is fine",
							filepath.Base(vf), x[0])})
				}
			}
		}
	}
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			var headers []plan.Pair
			if st.Request != nil {
				headers = st.Request.Headers
			}
			if st.Speed != nil {
				if st.Speed.Request != nil {
					headers = st.Speed.Request.Headers
				}
				if !slices.ContainsFunc(headers, literalCredential) && !reflect.DeepEqual(sqlrun.HidePlan(st).Speed, st.Speed) {
					file, line := at(st.Source)
					out = append(out, finding{Level: levelWarning, Check: "credential-in-test", ID: st.ID, File: file, Line: line,
						Message: fmt.Sprintf("step %s measures with something that looks secret, written in the test", st.ID),
						Fix:     "use a variable instead, such as {{api_token}}, and mark it secret in proofstack.json"})
				}
			}
			if st.Live != nil {
				for _, a := range st.Live.Actions {
					headers = append(headers, a.Headers...)
					if sqlrun.PlanSecrets(a) {
						file, line := at(st.Source)
						out = append(out, finding{Level: levelWarning, Check: "credential-in-test", ID: st.ID, File: file, Line: line,
							Message: fmt.Sprintf("step %s has %s %s something that looks secret, written in the test", st.ID, a.Client, a.Do),
							Fix:     "use a variable instead, such as {{socket_token}}, and mark it secret in proofstack.json"})
					}
					for _, q := range a.Query {
						if run.SecretName(q.Name) && q.Value != "" && !strings.Contains(q.Value, "{{") {
							file, line := at(st.Source)
							out = append(out, finding{Level: levelWarning, Check: "credential-in-test", ID: st.ID, File: file, Line: line,
								Message: fmt.Sprintf("step %s connects with %s, which looks secret, written in the test", st.ID, q.Name),
								Fix:     "use a variable instead, such as {{socket_token}}, and mark it secret in proofstack.json"})
						}
					}
				}
			}
			for _, h := range headers {
				if literalCredential(h) {
					file, line := at(st.Source)
					level := levelError
					if strings.EqualFold(h.Name, "Cookie") {
						level = levelWarning // often a harmless setting, such as theme=dark
					}
					out = append(out, finding{Level: level, Check: "credential-in-test", ID: st.ID, File: file, Line: line,
						Message: fmt.Sprintf("step %s sends a %s header with a value written in the test", st.ID, h.Name),
						Fix:     "use a variable instead, such as Bearer {{api_token}}, and mark it secret in proofstack.json"})
				}
			}
		}
	}
	return out
}

// lintCaps reports what each scenario needs that a format can't do.
func lintCaps(format string, caps plan.Caps, p *plan.Plan) []finding {
	var out []finding
	can := map[string]bool{"native " + format: true}
	for _, c := range caps.Claims() {
		can[c] = true
	}
	for _, sc := range p.Scenarios {
		var missing []string
		for _, u := range plan.Uses(sc) {
			if !can[u] {
				missing = append(missing, u)
			}
		}
		if len(missing) == 0 {
			continue
		}
		file, line := at(sc.Source)
		out = append(out, finding{Level: levelError, Check: "caps-gap", ID: sc.ID, File: file, Line: line,
			Message: fmt.Sprintf("%s can't write scenario %s: it needs %s", format, sc.ID, strings.Join(missing, ", ")),
			Fix:     "rewrite those checks with ones " + format + " has (proofstack formats --json lists them), or pick another format"})
	}
	return out
}

// at is where a scenario or step was read from, if anywhere.
func at(src *plan.Source) (string, int) {
	if src == nil {
		return "", 0
	}
	return src.File, src.Line
}

// hasID says whether id is written in text as a whole word: not as part of
// a longer id such as SC-10 or SC-1.2.
func hasID(text, id string) bool {
	edge := func(c byte) bool {
		return c == '.' || c == '-' || ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
	}
	for i := 0; ; {
		j := strings.Index(text[i:], id)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(id)
		if (start == 0 || !edge(text[start-1])) && (end == len(text) || !edge(text[end])) {
			return true
		}
		i = start + 1
	}
}

// stringList is a flag that can be given more than once.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/svcconfig"
)

// Lint levels.
const (
	lintError = "error" // up refuses the file
	lintWarn  = "warn"  // up starts, but something will likely go wrong
)

// lintProblem is one finding of envstack lint.
type lintProblem struct {
	Level string `json:"level"`
	Rule  string `json:"rule"`
	stackfile.Problem
}

type lintDoc struct {
	Stack    string         `json:"stack,omitempty"`
	File     string         `json:"file"`
	Errors   int            `json:"errors"`
	Warnings int            `json:"warnings"`
	Problems []*lintProblem `json:"problems"`
}

// lint runs envstack lint [--file F] [--strict]: everything Load refuses,
// then what Load lets through but that likely breaks later.
func (a *app) lint(args []string) error {
	fs := newFlags("lint")
	file := fs.String("file", defaultFile(), "the stack file")
	strict := fs.Bool("strict", false, "exit 2 on warnings too")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("lint takes flags only; run envstack lint -h", "lint doesn't take %q", pos[0])
	}
	doc, err := lintFile(*file)
	if err != nil {
		return err
	}
	if err := a.result(doc, func(w io.Writer) { printLint(w, doc) }); err != nil {
		return err
	}
	if doc.Errors > 0 || (*strict && doc.Warnings > 0) {
		return &cliError{Code: exitBadInput, shown: true}
	}
	return nil
}

// lintFile checks one stack file. It errs only when the file can't be
// read at all; problems with it come back in the document.
func lintFile(path string) (*lintDoc, error) {
	doc := &lintDoc{File: path, Problems: []*lintProblem{}}
	f, err := stackfile.Load(path)
	var se *stackfile.Error
	switch {
	case errors.As(err, &se):
		for _, p := range se.Problems {
			doc.add(lintError, "stack-file", p)
		}
		return doc, nil
	case err != nil:
		return nil, err
	}
	doc.Stack = f.Name
	for _, w := range f.Warnings {
		doc.add(lintWarn, "no-healthcheck", w)
	}
	name := baseName(path)
	for _, p := range lintReady(f, name) {
		doc.add(lintWarn, "no-ready-check", p)
	}
	for _, p := range lintCoverage(f, name) {
		doc.add(lintWarn, "not-covered", p)
	}
	for _, p := range lintSetKeys(f, name) {
		doc.add(lintWarn, "set-key-missing", p)
	}
	for _, p := range lintSecrets(f, name) {
		doc.add(lintWarn, "secret-value", p)
	}
	return doc, nil
}

func (d *lintDoc) add(level, rule string, p stackfile.Problem) {
	d.Problems = append(d.Problems, &lintProblem{Level: level, Rule: rule, Problem: p})
	if level == lintError {
		d.Errors++
	} else {
		d.Warnings++
	}
}

func printLint(w io.Writer, d *lintDoc) {
	t := term.For(w)
	for _, p := range d.Problems {
		tag := t.Red("ERROR")
		if p.Level == lintWarn {
			tag = t.Amber("WARN ")
		}
		fmt.Fprintf(w, "%s %s\n", tag, p.Problem)
	}
	if len(d.Problems) == 0 {
		fmt.Fprintf(w, "%s %s: no problems\n", t.Green("OK"), d.File)
		return
	}
	fmt.Fprintf(w, "%s: %s, %s\n", d.File, plural(d.Errors, "error"), plural(d.Warnings, "warning"))
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// lintReady flags host services with no ready check: up can only tell
// that they started, not that they answer.
func lintReady(f *stackfile.File, name string) []stackfile.Problem {
	var ps []stackfile.Problem
	for _, n := range sortedKeys(f.Services) {
		if f.Services[n].Ready != nil {
			continue
		}
		p := "$.services." + n
		fix := "add ready: { http: /healthz } (or the path it answers on), or ready: { tcp: true }"
		if f.Services[n].Port == 0 && !strings.Contains(fmt.Sprint(f.Services[n].Env), "${port}") {
			fix = "add ready: { command: [...] } that exits 0 once " + n + " works, or give it a port and an http check"
		}
		ps = append(ps, stackfile.Problem{File: name, Line: f.Line(p), Path: p,
			Message: n + " has no ready check, so up can only see that it started, not that it answers",
			Fix:     fix})
	}
	return ps
}

// lintCoverage flags parts that no surface reaches. A surface covers the
// parts its url names and everything they need, transitively.
func lintCoverage(f *stackfile.File, name string) []stackfile.Problem {
	if len(f.Surfaces) == 0 {
		if len(f.Services) == 0 {
			return nil
		}
		return []stackfile.Problem{{File: name, Line: 1, Path: "$.surfaces",
			Message: "has no surfaces, so health checks only that each part started, never that they work together",
			Fix:     "add a surface with a url and a check a person or test would use, like surfaces: { web: { url: ${web.url}, checks: [{ http: GET / }] } }"}}
	}
	covered := map[string]bool{}
	var walk func(string)
	walk = func(n string) {
		if covered[n] {
			return
		}
		covered[n] = true
		if s := f.Services[n]; s != nil {
			for _, m := range s.Needs {
				walk(m)
			}
		}
	}
	for _, s := range sortedKeys(f.Surfaces) {
		for _, part := range refParts(f.Surfaces[s].URL) {
			walk(part)
		}
	}
	var ps []stackfile.Problem
	for _, n := range sortedKeys(f.Services) {
		if !covered[n] {
			p := "$.services." + n
			ps = append(ps, stackfile.Problem{File: name, Line: f.Line(p), Path: p,
				Message: n + " is a service no surface reaches, directly or through needs",
				Fix:     "add a surface whose url is ${" + n + ".url}, or add " + n + " to the needs of a service a surface reaches"})
		}
	}
	for _, n := range sortedKeys(f.Dependencies) {
		if !covered[n] && f.Dependencies[n].Wait != "completed" {
			p := "$.dependencies." + n
			ps = append(ps, stackfile.Problem{File: name, Line: f.Line(p), Path: p,
				Message: n + " is a dependency no service under a surface needs",
				Fix:     "add " + n + " to the needs of the service that uses it, or remove it if nothing does"})
		}
	}
	return ps
}

var reRefPart = regexp.MustCompile(`\$\{([A-Za-z0-9_-]+)\.(?:url|host|port|admin_url)[^}]*\}`)

// refParts lists the parts a value names, like reader in ${reader.url}.
func refParts(s string) []string {
	var out []string
	for _, m := range reRefPart.FindAllStringSubmatch(s, -1) {
		if m[1] != "env" && m[1] != "port" {
			out = append(out, m[1])
		}
	}
	return out
}

// Secret-looking names and values. Local development passwords in a url
// (postgres://shop:shop@...) are left alone: they reach only the
// containers on this machine.
var (
	reSecretName  = regexp.MustCompile(`(?i)(password|passwd|secret|token|api_?key|private_?key|credential)`)
	reSecretValue = regexp.MustCompile(`^(sk_(live|test)_|ghp_|gho_|github_pat_|xox[bpas]-|AKIA[0-9A-Z]{12}|AIza|-----BEGIN)`)
)

// lintSecrets flags env and config values that look like real secrets
// written into the stack file instead of read from the environment.
func lintSecrets(f *stackfile.File, name string) []stackfile.Problem {
	var ps []stackfile.Problem
	check := func(path, key string, v any) {
		s, ok := v.(string)
		if !ok || !secretValue(key, s) {
			return
		}
		env := strings.ToUpper(regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(key, "_"))
		ps = append(ps, stackfile.Problem{File: name, Line: f.Line(path), Path: path,
			Message: key + " looks like a secret written into the stack file, which is committed",
			Fix:     "read it from the environment instead: ${env." + env + "}, and put the value in your shell or an untracked .env file"})
	}
	for _, n := range sortedKeys(f.Services) {
		s := f.Services[n]
		for _, k := range sortedKeys(s.Env) {
			check("$.services."+n+".env."+k, k, s.Env[k])
		}
		if c := f.ConfigOf(n); c != nil {
			for _, k := range sortedKeys(c.Set) {
				check("$.services."+n+".config.set."+k, k, c.Set[k])
			}
		}
	}
	return ps
}

// lintSetKeys flags config set keys the committed file doesn't have,
// which is how a renamed key shows up before a service starts with the
// wrong address.
func lintSetKeys(f *stackfile.File, name string) []stackfile.Problem {
	var ps []stackfile.Problem
	for _, n := range sortedKeys(f.Services) {
		c := f.ConfigOf(n)
		if c == nil || !svcconfig.Supported(c.File) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(f.Dir, c.File))
		if err != nil {
			continue
		}
		missing, err := svcconfig.Missing(src, sortedKeys(c.Set))
		if err != nil {
			continue
		}
		for _, k := range missing {
			path := "$.services." + n + ".config.set." + k
			ps = append(ps, stackfile.Problem{File: name, Line: f.Line(path), Path: path,
				Message: k + " isn't in " + c.File + ", so setting it adds a key the service may never read",
				Fix:     "check the key's name in " + c.File + "; it may have been renamed"})
		}
	}
	return ps
}

// secretValue says a literal value under key looks like a real secret.
func secretValue(key, s string) bool {
	if s == "" || strings.Contains(s, "${") {
		return false
	}
	return reSecretValue.MatchString(s) || reSecretName.MatchString(key) && looksSecret(s)
}

// looksSecret is a value under a secret-like name that isn't an obvious
// local placeholder.
func looksSecret(s string) bool {
	switch strings.ToLower(s) {
	case "dev", "test", "local", "secret", "password", "changeme", "example", "none", "true", "false":
		return false
	}
	return len(s) >= 12
}

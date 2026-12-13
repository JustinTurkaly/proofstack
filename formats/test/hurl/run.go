package hurl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// ErrNoHurl means the hurl binary isn't installed.
var ErrNoHurl = errors.New("hurl is not installed or not on PATH (see https://hurl.dev)")

// ErrNoTests means a folder has no .hurl files.
var ErrNoTests = errors.New("no .hurl files")

// RunOptions says how to run a folder of .hurl files.
type RunOptions struct {
	VarsFile string            // defaults to vars.env in the folder
	Vars     map[string]string // set or override variables, such as secrets from the environment
	Commit   string            // the commit under test, if known
	MaxBody  int               // largest response body kept, in bytes (default 16 KiB)
}

// FolderRun is a finished run: the Run IR, and Hurl's own exit code.
type FolderRun struct {
	Report   *run.Report
	Plan     *plan.Plan // the plan the run was read from
	HurlExit int
	Stderr   string // masked
}

// Run runs every .hurl file in dir with Hurl and turns Hurl's JSON report
// into Run IR, with each check's expected and actual value and secrets masked.
func Run(ctx context.Context, dir string, opts RunOptions) (*FolderRun, error) {
	bin, err := exec.LookPath("hurl")
	if err != nil {
		return nil, ErrNoHurl
	}
	p, lines, err := readPlan(dir)
	if err != nil {
		return nil, err
	}
	if opts.MaxBody == 0 {
		opts.MaxBody = 16 << 10
	}

	vars, secrets, err := runVars(dir, p, opts)
	if err != nil {
		return nil, err
	}
	mask := newMasker(secrets)

	tmp, err := os.MkdirTemp("", "proofstack-run-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	args := []string{"--test", "--report-json", tmp}
	for _, kv := range vars {
		flag := "--variable"
		if kv.secret {
			flag = "--secret"
		}
		args = append(args, flag, kv.name+"="+kv.value)
	}
	files, _ := hurlFiles(dir)
	for _, f := range files {
		args = append(args, filepath.Join(dir, f))
	}

	started := time.Now().UTC()
	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stderr, &stderr
	err = cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		return nil, err
	}
	elapsed := time.Since(started)

	reportBytes, err := os.ReadFile(filepath.Join(tmp, "report.json"))
	if err != nil {
		return nil, fmt.Errorf("hurl wrote no report (exit %d): %s", code, mask.text(lastLines(stderr.String(), 20)))
	}
	var results []hurlFileResult
	if err := json.Unmarshal(reportBytes, &results); err != nil {
		return nil, fmt.Errorf("reading hurl's report: %w", err)
	}

	// A secret a test captures (a session token, say) can show up again in
	// later responses, so hide its value everywhere, not just in the capture.
	for _, f := range results {
		for _, e := range f.Entries {
			for _, cp := range e.Captures {
				if v, ok := cp.Value.(string); ok && secretName(cp.Name) {
					mask.add(v)
				}
			}
		}
	}
	// Hurl names files by the path it was given; keep them relative to the folder.
	log := strings.ReplaceAll(stderr.String(), filepath.Clean(dir)+string(filepath.Separator), "")

	r := &run.Report{
		Schema:     run.Schema,
		Plan:       run.PlanRef{Title: p.Title, Ticket: p.Ticket, Hash: PlanHash(p)},
		Format:     "hurl",
		Commit:     opts.Commit,
		StartedAt:  started.Truncate(time.Millisecond),
		DurationMs: elapsed.Milliseconds(),
	}
	for _, kv := range vars {
		if kv.name == "base_url" && !kv.secret {
			r.Target = kv.value
		}
	}
	byFile := map[string]*hurlFileResult{}
	for i := range results {
		byFile[filepath.Base(results[i].Filename)] = &results[i]
	}
	conv := converter{mask: mask, maxBody: opts.MaxBody, storeDir: tmp, stderr: mask.text(log)}
	for _, sc := range p.Scenarios {
		r.Scenarios = append(r.Scenarios, conv.scenario(sc, lines, byFile[sc.Source.File]))
	}
	r.Status, r.Summary = rollUp(r.Scenarios)
	return &FolderRun{Report: r, Plan: p, HurlExit: code, Stderr: conv.stderr}, nil
}

type runVar struct {
	name, value string
	secret      bool
}

// runVars collects the variables for a run: the vars file, then
// PROOFSTACK_VAR_<name> from the environment, then opts.Vars. A variable is
// secret when the plan says so or its name looks like one.
func runVars(dir string, p *plan.Plan, opts RunOptions) ([]runVar, []string, error) {
	values := map[string]string{}
	var order []string
	set := func(k, v string) {
		if _, ok := values[k]; !ok {
			order = append(order, k)
		}
		values[k] = v
	}
	file := opts.VarsFile
	if file == "" {
		file = VarsFile(dir)
	}
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") {
				set(strings.TrimSpace(k), strings.TrimSpace(v))
			}
		}
	}
	secret := map[string]bool{}
	for _, v := range p.Vars {
		secret[v.Name] = v.Secret
		if _, ok := values[v.Name]; !ok && v.Value != "" && !v.Secret {
			set(v.Name, v.Value)
		}
		if env, ok := os.LookupEnv("PROOFSTACK_VAR_" + v.Name); ok {
			set(v.Name, env)
		}
	}
	for k, v := range opts.Vars {
		set(k, v)
	}
	var out []runVar
	var secrets []string
	for _, k := range order {
		s := secret[k] || secretName(k)
		out = append(out, runVar{name: k, value: values[k], secret: s})
		if s {
			secrets = append(secrets, values[k])
		}
	}
	return out, secrets, nil
}

// PlanHash is a short fingerprint of a plan, saved with each run so a
// later look can tell whether the tests changed since.
func PlanHash(p *plan.Plan) string {
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// What Hurl's --report-json writes, as far as a run needs.
type hurlFileResult struct {
	Filename string      `json:"filename"`
	Success  bool        `json:"success"`
	Time     int64       `json:"time"`
	Entries  []hurlEntry `json:"entries"`
}

type hurlEntry struct {
	Index    int           `json:"index"`
	Line     int           `json:"line"`
	Time     int64         `json:"time"`
	Asserts  []hurlAssert  `json:"asserts"`
	Captures []hurlCapture `json:"captures"`
	Calls    []hurlCall    `json:"calls"`
}

type hurlAssert struct {
	Line    int    `json:"line"`
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type hurlCapture struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type hurlCall struct {
	Response struct {
		Status  int         `json:"status"`
		Headers []plan.Pair `json:"headers"`
		Body    string      `json:"body"` // a file under the report's store
	} `json:"response"`
}

type converter struct {
	mask     *masker
	maxBody  int
	storeDir string
	stderr   string
}

func (c converter) scenario(sc plan.Scenario, lines assertLines, f *hurlFileResult) run.Scenario {
	out := run.Scenario{ID: sc.ID, Title: sc.Title, Steps: []run.Step{}}
	tries := map[int][]hurlEntry{}
	if f != nil {
		out.DurationMs = f.Time
		for _, e := range f.Entries {
			tries[e.Index] = append(tries[e.Index], e)
		}
	}
	stopped := false
	for k, st := range sc.Steps {
		s := run.Step{ID: st.ID, Name: st.Name}
		entries := tries[k+1]
		switch {
		case f == nil || len(entries) == 0 || stopped:
			s.Status = run.Skipped
		default:
			c.fill(&s, st, lines[st.ID], entries)
		}
		if s.Status != run.Passed {
			stopped = true
		}
		out.Steps = append(out.Steps, s)
	}
	out.Status = scenarioStatus(out.Steps)
	return out
}

func (c converter) fill(s *run.Step, st plan.Step, lines []int, entries []hurlEntry) {
	last := entries[len(entries)-1]
	s.Tries = len(entries)
	for _, e := range entries {
		s.DurationMs += e.Time
	}
	if len(last.Calls) == 0 {
		s.Status = run.Errored
		s.Error = c.errorFor(st)
		return
	}
	call := last.Calls[len(last.Calls)-1]
	s.Response = c.response(call)
	for _, cp := range last.Captures {
		v := fmt.Sprint(cp.Value)
		if b, err := json.Marshal(cp.Value); err == nil && !isString(cp.Value) {
			v = string(b)
		}
		masked, was := c.mask.value(cp.Name, v)
		s.Captures = append(s.Captures, run.Captured{Name: cp.Name, Value: masked, Masked: was})
	}

	byLine := map[int][]hurlAssert{}
	for _, a := range last.Asserts {
		byLine[a.Line] = append(byLine[a.Line], a)
	}
	s.Status = run.Passed
	for i, line := range lines {
		var e plan.Expect
		if i < len(st.Expect) {
			e = st.Expect[i]
		} else {
			e = plan.Expect{Subject: "native", Op: "native"}
		}
		res := run.ExpectResult{Subject: e.Subject, Name: e.Name, Path: e.Path, Op: e.Op, Status: run.Passed}
		if len(e.Value) > 0 {
			res.Expected = json.RawMessage(c.mask.text(string(e.Value)))
		}
		got := byLine[line]
		if len(got) == 0 {
			res.Status = run.Skipped
		}
		for _, a := range got {
			if !a.Success {
				res.Status = run.Failed
				res.Message = c.mask.text(firstLine(a.Message, line))
				if act := actualFrom(a.Message); act != "" {
					res.Actual = actualJSON(c.mask.text(act))
				}
			}
		}
		if res.Status == run.Failed {
			s.Status = run.Failed
		}
		s.Expects = append(s.Expects, res)
	}
}

func isString(v any) bool { _, ok := v.(string); return ok }

// actualJSON keeps Hurl's actual value as JSON when it is JSON, and as a
// string otherwise.
func actualJSON(s string) json.RawMessage {
	if json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	b, _ := json.Marshal(s)
	return b
}

// firstLine pulls the useful line out of Hurl's multi-line failure message.
func firstLine(msg string, line int) string {
	for _, l := range strings.Split(msg, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, fmt.Sprint(line)+" |") || strings.HasPrefix(t, "|   actual") || strings.HasPrefix(t, "|   expected") {
			continue
		}
		if t != "" && !strings.HasPrefix(t, "-->") && !strings.HasPrefix(t, "|") {
			return t
		}
	}
	return "check failed"
}

func (c converter) response(call hurlCall) *run.Response {
	r := &run.Response{Status: call.Response.Status}
	for _, h := range call.Response.Headers {
		r.Headers = append(r.Headers, run.Pair{Name: h.Name, Value: c.mask.header(h.Name, h.Value)})
	}
	if call.Response.Body != "" {
		path := filepath.Join(c.storeDir, filepath.Clean("/"+call.Response.Body))
		if b, err := os.ReadFile(path); err == nil {
			if len(b) > c.maxBody {
				b, r.Truncated = b[:c.maxBody], true
			}
			r.Body = c.mask.text(string(b))
		}
	}
	return r
}

// errorFor finds Hurl's error text for a step that never got a response.
func (c converter) errorFor(st plan.Step) string {
	if st.Source == nil {
		return "no response"
	}
	marker := fmt.Sprintf("%s:%d:", st.Source.File, st.Source.Line)
	lines := strings.Split(c.stderr, "\n")
	for i, l := range lines {
		if !strings.Contains(l, marker) {
			continue
		}
		start := i
		for start > 0 && !strings.HasPrefix(lines[start], "error:") {
			start--
		}
		end := i + 1
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[end]), "|\n") && end-start < 12 {
			end++
		}
		return strings.TrimRight(strings.Join(lines[start:end], "\n"), " |\n")
	}
	return "no response"
}

func scenarioStatus(steps []run.Step) string {
	status := run.Skipped
	for _, s := range steps {
		switch s.Status {
		case run.Errored:
			return run.Errored
		case run.Failed:
			status = run.Failed
		case run.Passed:
			if status == run.Skipped {
				status = run.Passed
			}
		}
	}
	return status
}

func rollUp(scs []run.Scenario) (string, run.Summary) {
	var sum run.Summary
	failed, errored := false, false
	for _, sc := range scs {
		for _, s := range sc.Steps {
			switch s.Status {
			case run.Passed:
				sum.Passed++
			case run.Failed:
				sum.Failed++
				failed = true
			case run.Skipped:
				sum.Skipped++
			case run.Errored:
				sum.Errored++
				errored = true
			}
		}
	}
	switch {
	case failed:
		return run.Failed, sum
	case errored:
		return run.Errored, sum
	case sum.Passed == 0:
		return run.Skipped, sum
	}
	return run.Passed, sum
}

package hurl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
)

// ErrNoHurl means the hurl binary isn't installed.
var ErrNoHurl = backend.MissingTool("hurl is not installed or not on PATH (see https://hurl.dev)")

// ErrNoTests means a folder has no .hurl files.
var ErrNoTests = errors.New("no .hurl files")

// RunOptions says how to run a folder of .hurl files.
type RunOptions struct {
	VarsFile string            // defaults to vars.env in the folder
	Vars     map[string]string // set or override variables, such as secrets from the environment
	Commit   string            // the commit under test, if known
	MaxBody  int               // largest response body kept, in bytes (default 16 KiB)
	// Warn gets warnings about the Hurl used, such as a version that isn't
	// the pinned one (default os.Stderr).
	Warn io.Writer
}

// FolderRun is a finished run: the Run IR, and Hurl's own exit code.
type FolderRun struct {
	Report   *run.Report
	Plan     *plan.Plan // the plan the run was read from
	HurlExit int
	Stderr   string // masked
	// Captures holds the raw value of every capture, for the steps a
	// later run hands them to. It never goes in a report.
	Captures map[string]string
	// Secrets are the secret values the run hid, including ones the
	// tests captured, so a replay of the run can hide them too.
	Secrets []string
}

// Run runs every .hurl file in dir with Hurl and turns Hurl's JSON report
// into Run IR, with each check's expected and actual value and secrets masked.
func Run(ctx context.Context, dir string, opts RunOptions) (*FolderRun, error) {
	h, err := Find(ctx)
	if err != nil {
		return nil, err
	}
	if opts.Warn == nil {
		opts.Warn = os.Stderr
	}
	Warn(opts.Warn, h)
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
	if sqlrun.Has(p) {
		return runWithSQL(ctx, dir, p, vars, opts)
	}
	mask := run.NewMasker(secrets)

	tmp, err := os.MkdirTemp("", "proofstack-run-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	args := []string{"--test", "--report-json", tmp}
	for _, kv := range vars {
		flag := "--variable"
		if kv.Secret {
			flag = "--secret"
		}
		args = append(args, flag, kv.Name+"="+kv.Value)
	}
	files, _ := hurlFiles(dir)
	for _, f := range files {
		args = append(args, filepath.Join(dir, f))
	}

	started := time.Now().UTC()
	cmd := h.Command(ctx, []string{dir, tmp}, args...)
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
		return nil, fmt.Errorf("hurl wrote no report (exit %d): %s", code, mask.Text(run.LastLines(stderr.String(), 20)))
	}
	var results []hurlFileResult
	if err := json.Unmarshal(reportBytes, &results); err != nil {
		return nil, fmt.Errorf("reading hurl's report: %w", err)
	}

	// A secret a test captures (a session token, say) can show up again in
	// later responses, so hide its value everywhere, not just in the capture.
	raw := map[string]string{}
	for _, f := range results {
		for _, e := range f.Entries {
			for _, cp := range e.Captures {
				if v, ok := cp.Value.(string); ok && run.SecretName(cp.Name) {
					mask.Add(v)
				}
				raw[cp.Name] = captureText(cp.Value)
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
		if kv.Name == "base_url" && !kv.Secret {
			r.Target = kv.Value
		}
	}
	byFile := map[string]*hurlFileResult{}
	for i := range results {
		byFile[filepath.Base(results[i].Filename)] = &results[i]
	}
	conv := converter{mask: mask, maxBody: opts.MaxBody, storeDir: tmp, stderr: mask.Text(log)}
	for _, sc := range p.Scenarios {
		r.Scenarios = append(r.Scenarios, conv.scenario(sc, lines, byFile[sc.Source.File]))
	}
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	return &FolderRun{Report: r, Plan: p, HurlExit: code, Stderr: conv.stderr, Captures: raw, Secrets: mask.Values()}, nil
}

// runVars collects the variables for a run (see plan.ResolveVars) and the
// values to mask.
func runVars(dir string, p *plan.Plan, opts RunOptions) ([]plan.RunVar, []string, error) {
	file := opts.VarsFile
	if file == "" {
		file = plan.VarsFile(dir)
	}
	vars, err := plan.ResolveVars(p, file, opts.Vars, run.SecretName)
	var secrets []string
	for _, v := range vars {
		if v.Secret {
			secrets = append(secrets, v.Value)
		}
	}
	return vars, secrets, err
}

// PlanHash is a short fingerprint of a plan; see plan.Hash.
func PlanHash(p *plan.Plan) string { return plan.Hash(p) }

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
	mask     *run.Masker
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
	out.Status = run.ScenarioStatus(out.Steps)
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
		v := captureText(cp.Value)
		masked, was := c.mask.Value(cp.Name, v)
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
			res.Expected = json.RawMessage(c.mask.Text(string(e.Value)))
		}
		got := byLine[line]
		if len(got) == 0 {
			res.Status = run.Skipped
		}
		for _, a := range got {
			if !a.Success {
				res.Status = run.Failed
				// Hurl's own account: the assert as written, what it
				// expected and what came back (HONEY-215).
				res.Message = c.mask.Text(assertFailure(a.Message, line))
				if act := actualFrom(a.Message); act != "" {
					res.Actual = run.JSONValue(c.mask.Text(act))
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

// captureText is a captured value as later steps see it: a string as is,
// anything else as JSON.
func captureText(v any) string {
	if b, err := json.Marshal(v); err == nil && !isString(v) {
		return string(b)
	}
	return fmt.Sprint(v)
}

// actualJSON keeps Hurl's actual value as JSON when it is JSON, and as a
// string otherwise.

// assertFailure is a failed assert as Hurl reported it: the assert line as
// written, then Hurl's expected and actual lines and any note it added, such
// as
//
//	jsonpath "$.users[0].email" includes "a@b.c"
//	expected: includes string <a@b.c>
//	actual: string <a@b.c>
//	types between actual and expected are not consistent
//
// When the message isn't in that shape, it is Hurl's message unchanged
// (HONEY-215 R2), masked like every other message.
func assertFailure(msg string, line int) string {
	var written string
	var rest []string
	prefix := fmt.Sprint(line) + " |"
	for _, l := range strings.Split(msg, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, prefix):
			written = strings.TrimSpace(strings.TrimPrefix(t, prefix))
		case strings.HasPrefix(t, "|"):
			body := strings.TrimSpace(strings.TrimPrefix(t, "|"))
			for _, k := range []string{"expected:", "actual:"} {
				if v, ok := strings.CutPrefix(body, k); ok {
					rest = append(rest, k+" "+strings.TrimSpace(v))
				}
			}
			if v, ok := strings.CutPrefix(body, ">>>"); ok {
				rest = append(rest, strings.TrimSpace(v))
			}
			if strings.HasPrefix(body, "^") {
				rest = append(rest, strings.TrimSpace(strings.TrimLeft(body, "^ ")))
			}
		}
	}
	if written == "" || len(rest) == 0 {
		return strings.TrimSpace(msg)
	}
	// Hurl writes actual first; expected reads better first.
	for i := 0; i+1 < len(rest); i++ {
		if strings.HasPrefix(rest[i], "actual:") && strings.HasPrefix(rest[i+1], "expected:") {
			rest[i], rest[i+1] = rest[i+1], rest[i]
			break
		}
	}
	return written + "\n" + strings.Join(rest, "\n")
}

func (c converter) response(call hurlCall) *run.Response {
	r := &run.Response{Status: call.Response.Status}
	for _, h := range call.Response.Headers {
		r.Headers = append(r.Headers, run.Pair{Name: h.Name, Value: c.mask.Header(h.Name, h.Value)})
	}
	if call.Response.Body != "" {
		path := filepath.Join(c.storeDir, filepath.Clean("/"+call.Response.Body))
		if b, err := os.ReadFile(path); err == nil {
			if len(b) > c.maxBody {
				b, r.Truncated = b[:c.maxBody], true
			}
			if r.Truncated {
				r.Body = c.mask.Cut(string(b))
			} else {
				r.Body = c.mask.Text(string(b))
			}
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

// runWithSQL runs a folder whose plan has sql steps: Hurl runs the requests
// between them, and Proofstack runs each sql step in between (see
// sqlrun.Interleave).
func runWithSQL(ctx context.Context, dir string, p *plan.Plan, vars []plan.RunVar, opts RunOptions) (*FolderRun, error) {
	code := 0
	seg := func(ctx context.Context, sub string, v map[string]string) (*run.Report, map[string]string, string, error) {
		res, err := Run(ctx, sub, RunOptions{Vars: v, Commit: opts.Commit, MaxBody: opts.MaxBody, Warn: opts.Warn})
		if err != nil {
			return nil, nil, "", err
		}
		code = combineExit(code, res.HurlExit)
		return res.Report, res.Captures, res.Stderr, nil
	}
	r, exit, stderr, err := sqlrun.Interleave(ctx, sqlrun.Folder{
		Dir: dir, Plan: p, Format: "hurl", Emit: Emit, Run: seg, Vars: vars, Commit: opts.Commit,
	})
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		code = combineExit(code, 1)
	}
	if code == 0 && r.Status != run.Passed {
		code = 4 // a sql check failed: the same as a failed Hurl assert
	}
	return &FolderRun{Report: r, Plan: p, HurlExit: code, Stderr: stderr}, nil
}

// combineExit keeps the worst of two Hurl exit codes: anything but 0, 3 and
// 4 is an error and wins, and otherwise the larger.
func combineExit(a, b int) int {
	isResult := func(c int) bool { return c == 0 || c == 3 || c == 4 }
	switch {
	case !isResult(a):
		return a
	case !isResult(b):
		return b
	case b > a:
		return b
	}
	return a
}

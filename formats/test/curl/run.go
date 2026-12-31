package curl

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
)

// ErrNoTools means bash, curl or jq isn't installed.
var ErrNoTools = backend.MissingTool("the curl back end needs bash, curl and jq on PATH")

// RunOptions says how to run a folder of curl tests.
type RunOptions struct {
	VarsFile string            // defaults to vars.env in the folder
	Vars     map[string]string // set or override variables, such as secrets from the environment
	Commit   string            // the commit under test, if known
	MaxBody  int               // largest response body kept, in bytes (default 16 KiB)
}

// FolderRun is a finished run: the Run IR and the scripts' combined output.
type FolderRun struct {
	Report *run.Report
	Plan   *plan.Plan
	Exit   int    // the highest exit code of any script
	Stderr string // masked
	// Captures holds the raw value of every capture, for the steps a
	// later run hands them to. It never goes in a report.
	Captures map[string]string
	// Secrets are the secret values the run hid, including ones the
	// tests captured, so a replay of the run can hide them too.
	Secrets []string
}

// line is what the runtime prints for each step.
type line struct {
	Step       string `json:"step"`
	Status     string `json:"status"`
	Tries      int    `json:"tries"`
	DurationMs int64  `json:"duration_ms"`
	Expects    []struct {
		Status  string          `json:"status"`
		Actual  json.RawMessage `json:"actual"`
		Message string          `json:"message"`
	} `json:"expects"`
	Captures []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"captures"`
	Response *struct {
		Status    int        `json:"status"`
		Headers   []run.Pair `json:"headers"`
		Body      string     `json:"body"`
		ExitCode  *int       `json:"exit_code"`
		Stdout    string     `json:"stdout"`
		Stderr    string     `json:"stderr"`
		Truncated bool       `json:"truncated"`
	} `json:"response"`
	Error string `json:"error"`
}

// Run runs each scenario's script with bash and turns the runtime's JSON
// lines into Run IR, with each check's expected and actual value and
// secrets masked.
func Run(ctx context.Context, dir string, opts RunOptions) (*FolderRun, error) {
	for _, tool := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			return nil, ErrNoTools
		}
	}
	p, made, err := readFolder(dir)
	if err != nil {
		return nil, err
	}
	if opts.MaxBody == 0 {
		opts.MaxBody = 16 << 10
	}
	file := opts.VarsFile
	if file == "" {
		file = plan.VarsFile(dir)
	}
	vars, err := plan.ResolveVars(p, file, opts.Vars, run.SecretName)
	if err != nil {
		return nil, err
	}
	if sqlrun.Has(p) {
		return runWithSQL(ctx, dir, p, vars, opts)
	}
	values := map[string]string{}
	var secrets []string
	for _, v := range vars {
		values[v.Name] = v.Value
		if v.Secret {
			secrets = append(secrets, v.Value)
		}
	}
	mask := run.NewMasker(secrets)

	tmp, err := os.MkdirTemp("", "proofstack-curl-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	scripts := dir
	if made != nil {
		scripts = filepath.Join(tmp, "scripts")
		if err := backend.Write(scripts, made); err != nil {
			return nil, err
		}
	}
	varsJSON := filepath.Join(tmp, "vars.json")
	b, _ := json.Marshal(values)
	if err := os.WriteFile(varsJSON, b, 0o600); err != nil {
		return nil, err
	}

	r := &run.Report{
		Schema:    run.Schema,
		Plan:      run.PlanRef{Title: p.Title, Ticket: p.Ticket, Hash: plan.Hash(p)},
		Format:    "curl",
		Commit:    opts.Commit,
		Target:    values["base_url"],
		StartedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	for _, v := range vars {
		if v.Name == "base_url" && v.Secret {
			r.Target = ""
		}
	}
	res := &FolderRun{Report: r, Plan: p, Captures: map[string]string{}}
	var stderr strings.Builder
	outs := make([]map[string]line, len(p.Scenarios))
	times := make([]int64, len(p.Scenarios))
	exits := make([]int, len(p.Scenarios))
	errs := make([]string, len(p.Scenarios))
	for i, sc := range p.Scenarios {
		out := filepath.Join(tmp, fmt.Sprintf("out-%d.jsonl", i))
		cmd := exec.CommandContext(ctx, "bash", filepath.Join(scripts, sc.Source.File))
		cmd.WaitDelay = time.Second // a stopped script's curl may hold its output open
		cmd.Env = append(os.Environ(),
			"PROOFSTACK_OUT="+out,
			"PROOFSTACK_VARS_JSON="+varsJSON,
			"PROOFSTACK_MAX_BODY="+strconv.Itoa(opts.MaxBody))
		var errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &errBuf, &errBuf
		started := time.Now()
		err := cmd.Run()
		times[i] = time.Since(started).Milliseconds()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			exits[i] = exit.ExitCode() // -1 when a signal stopped it
			res.Exit = max(res.Exit, exits[i])
		case err != nil:
			return nil, err
		}
		// Bash names the script it ran; the temporary folder it was made in
		// means nothing once the run is over.
		errs[i] = strings.ReplaceAll(errBuf.String(), scripts, dir)
		for _, l := range strings.Split(strings.TrimRight(errs[i], "\n"), "\n") {
			if strings.TrimSpace(l) != "" {
				fmt.Fprintf(&stderr, "%s: %s\n", sc.Source.File, l)
			}
		}
		if outs[i], err = readLines(out); err != nil {
			return nil, fmt.Errorf("%s: %w", sc.Source.File, err)
		}
		// A secret a step captures can show up again later, so hide it everywhere.
		for _, l := range outs[i] {
			for _, c := range l.Captures {
				if run.SecretName(c.Name) {
					mask.Add(c.Value)
				}
				res.Captures[c.Name] = c.Value
			}
		}
	}
	r.DurationMs = time.Since(r.StartedAt).Milliseconds()
	res.Stderr = mask.Text(stderr.String())
	res.Secrets = mask.Values()
	for i, sc := range p.Scenarios {
		r.Scenarios = append(r.Scenarios, convert(sc, outs[i], times[i], exits[i], mask.Text(errs[i]), mask))
	}
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	return res, nil
}

func readLines(path string) (map[string]line, error) {
	out := map[string]line{}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil // the script stopped before its first step
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 64<<10), 64<<20)
	for s.Scan() {
		var l line
		if err := json.Unmarshal(s.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("reading the runtime's output: %w", err)
		}
		out[l.Step] = l
	}
	return out, s.Err()
}

// convert builds a scenario's results. A step after one that did not pass
// is skipped. The first step the script never reported, with no failure
// before it, errored: the script died, was killed or exited early, and a
// run must never read that as a pass.
func convert(sc plan.Scenario, lines map[string]line, ms int64, exit int, stderr string, mask *run.Masker) run.Scenario {
	out := run.Scenario{ID: sc.ID, Title: sc.Title, DurationMs: ms, Steps: []run.Step{}}
	stopped := false
	for _, st := range sc.Steps {
		s := run.Step{ID: st.ID, Name: st.Name, Status: run.Skipped}
		if l, ok := lines[st.ID]; ok {
			fill(&s, st, l, mask)
			stopped = stopped || s.Status != run.Passed
		} else if !stopped {
			s.Status, s.Error = run.Errored, stoppedEarly(exit, stderr)
			stopped = true
		}
		out.Steps = append(out.Steps, s)
	}
	out.Status = run.ScenarioStatus(out.Steps)
	return out
}

func stoppedEarly(exit int, stderr string) string {
	why := fmt.Sprintf("the script stopped before this step (exit %d)", exit)
	if exit < 0 {
		why = "the script was stopped by a signal before this step"
	}
	if t := strings.TrimSpace(stderr); t != "" {
		why += ":\n" + run.LastLines(t, 12)
	}
	return why
}

func fill(s *run.Step, st plan.Step, l line, mask *run.Masker) {
	s.Status, s.Tries, s.DurationMs = l.Status, l.Tries, l.DurationMs
	s.Error = mask.Text(l.Error)
	if l.Response != nil {
		text := mask.Text
		if l.Response.Truncated {
			text = mask.Cut // a cut can split a secret, so hide a part left at the end
		}
		resp := &run.Response{Status: l.Response.Status, Body: text(l.Response.Body), Truncated: l.Response.Truncated,
			ExitCode: l.Response.ExitCode, Stdout: text(l.Response.Stdout), Stderr: text(l.Response.Stderr)}
		for _, h := range l.Response.Headers {
			resp.Headers = append(resp.Headers, run.Pair{Name: h.Name, Value: mask.Header(h.Name, h.Value)})
		}
		s.Response = resp
	}
	for _, c := range l.Captures {
		v, masked := mask.Value(c.Name, c.Value)
		s.Captures = append(s.Captures, run.Captured{Name: c.Name, Value: v, Masked: masked})
	}
	for i, e := range st.Expect {
		res := run.ExpectResult{Subject: e.Subject, Name: e.Name, Path: e.Path, Op: e.Op, Status: run.Skipped}
		if len(e.Value) > 0 {
			res.Expected = run.JSONValue(mask.Text(string(e.Value)))
		}
		if i < len(l.Expects) {
			got := l.Expects[i]
			res.Status, res.Message = got.Status, mask.Text(got.Message)
			if res.Status == run.Failed && len(got.Actual) > 0 {
				res.Actual = run.JSONValue(mask.Text(string(got.Actual)))
			}
		}
		s.Expects = append(s.Expects, res)
	}
}

// runWithSQL runs a folder whose plan has sql steps: the scripts run the
// steps between them, and Proofstack runs each sql step in between (see
// sqlrun.Interleave).
func runWithSQL(ctx context.Context, dir string, p *plan.Plan, vars []plan.RunVar, opts RunOptions) (*FolderRun, error) {
	exit := 0
	seg := func(ctx context.Context, sub string, v map[string]string) (*run.Report, map[string]string, string, error) {
		res, err := Run(ctx, sub, RunOptions{Vars: v, Commit: opts.Commit, MaxBody: opts.MaxBody})
		if err != nil {
			return nil, nil, "", err
		}
		exit = max(exit, res.Exit)
		return res.Report, res.Captures, res.Stderr, nil
	}
	r, e, stderr, err := sqlrun.Interleave(ctx, sqlrun.Folder{
		Dir: dir, Plan: p, Format: "curl", Emit: Emit, Run: seg, Vars: vars, Commit: opts.Commit,
	})
	if err != nil {
		return nil, err
	}
	exit = max(exit, e)
	if exit == 0 && r.Status != run.Passed {
		exit = 1
	}
	return &FolderRun{Report: r, Plan: p, Exit: exit, Stderr: stderr}, nil
}

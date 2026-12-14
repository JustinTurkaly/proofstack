package curl

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// HONEY-221: cli steps are written, read back and run.
func TestCLISteps(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "here.txt"), []byte("found\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const secret = "pw-very-secret-42"
	sh := func(id, name, script string) plan.Step {
		return plan.Step{ID: id, Kind: plan.KindCLI, Name: name, CLI: &plan.CLI{Command: "sh", Args: []string{"-c", script}}}
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "CLI", Vars: []plan.Var{{Name: "who", Value: "Ada"}, {Name: "db_password", Secret: true}, {Name: "work", Value: work}},
		Scenarios: []plan.Scenario{
			{ID: "SC-1", Title: "A tool that prints JSON", Steps: []plan.Step{
				{ID: "SC-1.1", Kind: plan.KindCLI, Name: "Print a document",
					CLI: &plan.CLI{Command: "sh", Args: []string{"-c", `printf '{"name":"%s","n":%s,"pw":"%s"}\n' "$WHO" 2 "$PW"`},
						Env: []plan.Pair{{Name: "WHO", Value: "{{who}}"}, {Name: "PW", Value: "{{db_password}}"}}},
					Expect: []plan.Expect{
						{Subject: "exit_code", Op: "equals", Value: raw(`0`)},
						{Subject: "json", Path: "$.name", Op: "equals", Value: raw(`"Ada"`)},
						{Subject: "json", Path: "$.n", Op: "is_type", Value: raw(`"integer"`)},
						{Subject: "stderr", Op: "is_empty"},
					},
					Capture: []plan.Capture{{Name: "name", Subject: "json", Path: "$.name"}, {Name: "code", Subject: "exit_code"}}},
				{ID: "SC-1.2", Kind: plan.KindCLI, Name: "Read a file in a folder", CLI: &plan.CLI{Command: "cat", Args: []string{"here.txt"}, Dir: "{{work}}"},
					Expect: []plan.Expect{{Subject: "stdout", Op: "equals", Value: raw(`"found\n"`)}}},
				sh("SC-1.3", "Fail with the captured name", `echo "no {{name}} ({{code}})" >&2; exit 2`),
			}},
			{ID: "SC-2", Title: "A command that is not there", Steps: []plan.Step{
				{ID: "SC-2.1", Kind: plan.KindCLI, Name: "Run it", CLI: &plan.CLI{Command: "no-such-tool-xyz"},
					Expect: []plan.Expect{{Subject: "exit_code", Op: "equals", Value: raw(`0`)}}},
			}},
			{ID: "SC-3", Title: "A folder that is not there", Steps: []plan.Step{
				{ID: "SC-3.1", Kind: plan.KindCLI, Name: "Run it", CLI: &plan.CLI{Command: "true", Dir: "/no/such/folder"}},
			}},
			{ID: "SC-4", Title: "Wait for a file", Steps: []plan.Step{
				sh("SC-4.1", "Count tries", `n=$(cat count 2>/dev/null || echo 0); n=$((n+1)); echo $n > count; echo $n`),
				{ID: "SC-4.2", Kind: plan.KindWait, Name: "Until the third try", Wait: &plan.Wait{Step: "SC-4.1", TimeoutMs: 2000, IntervalMs: 20},
					Expect: []plan.Expect{{Subject: "stdout", Op: "starts_with", Value: raw(`"3"`)}}},
			}},
			{ID: "SC-5", Title: "Arguments that look like flags", Steps: []plan.Step{
				{ID: "SC-5.1", Kind: plan.KindCLI, Name: "Pass them through", CLI: &plan.CLI{Command: "printf", Args: []string{"%s|", "--json", "-n", "--arg"}},
					Expect: []plan.Expect{{Subject: "stdout", Op: "equals", Value: raw(`"--json|-n|--arg|"`)}}},
			}},
		}}
	p.Scenarios[0].Steps[2].Expect = []plan.Expect{
		{Subject: "exit_code", Op: "equals", Value: raw(`2`)},
		{Subject: "stderr", Op: "equals", Value: raw(`"no Ada (0)\n"`)},
		{Subject: "stdout", Op: "is_empty"},
		{Subject: "exit_code", Op: "equals", Value: raw(`0`)}, // fails on purpose
	}
	p.Scenarios[3].Steps[0].CLI.Dir = "{{work}}"

	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	write(t, dir, files)

	// R1: the scripts read back to the same plan.
	back, err := ReadPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	stripSources(back)
	want, _ := json.Marshal(p.Scenarios)
	got, _ := json.Marshal(back.Scenarios)
	if string(want) != string(got) {
		t.Fatalf("round trip changed the plan:\n got %s\nwant %s", got, want)
	}

	res, err := Run(context.Background(), dir, RunOptions{Vars: map[string]string{"db_password": secret}})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if errs := run.Check(r); len(errs) > 0 {
		t.Fatalf("not valid Run IR: %v", errs)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), secret) {
		t.Fatalf("a secret variable leaked into the run:\n%s", b)
	}
	step := func(sc, st int) run.Step { return r.Scenarios[sc].Steps[st] }

	s := step(0, 0)
	if s.Status != run.Passed || s.Response == nil || s.Response.ExitCode == nil || *s.Response.ExitCode != 0 {
		t.Fatalf("SC-1.1: %+v", s)
	}
	if !strings.Contains(s.Response.Stdout, `"name":"Ada"`) || !strings.Contains(s.Response.Stdout, run.Masked) {
		t.Errorf("SC-1.1 stdout: %q", s.Response.Stdout)
	}
	if len(s.Captures) != 2 || s.Captures[0].Value != "Ada" || s.Captures[1].Value != "0" {
		t.Errorf("SC-1.1 captures: %+v", s.Captures)
	}
	if s := step(0, 1); s.Status != run.Passed {
		t.Errorf("SC-1.2 (dir): %+v", s)
	}
	s = step(0, 2)
	if s.Status != run.Failed || s.Response == nil || *s.Response.ExitCode != 2 || s.Response.Stderr != "no Ada (0)\n" {
		t.Errorf("SC-1.3: %+v %+v", s, s.Response)
	}
	for i, wantStatus := range []string{run.Passed, run.Passed, run.Passed, run.Failed} {
		if s.Expects[i].Status != wantStatus {
			t.Errorf("SC-1.3 check %d: %s, want %s", i, s.Expects[i].Status, wantStatus)
		}
	}
	if string(s.Expects[3].Actual) != "2" {
		t.Errorf("SC-1.3 failed check actual: %s", s.Expects[3].Actual)
	}
	if s := step(1, 0); s.Status != run.Errored || !strings.Contains(s.Error, "no-such-tool-xyz is not installed") {
		t.Errorf("missing command: %+v", s)
	}
	if s := step(2, 0); s.Status != run.Errored || !strings.Contains(s.Error, "/no/such/folder does not exist") {
		t.Errorf("missing folder: %+v", s)
	}
	if s := step(3, 1); s.Status != run.Passed || s.Tries < 2 {
		t.Errorf("wait on a command: %+v", s)
	}
	if s := step(4, 0); s.Status != run.Passed {
		t.Errorf("arguments that look like flags: %+v %+v", s, s.Response)
	}
}

// R5: long output is cut at the body limit and marked.
func TestCLIOutputCut(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq", "head"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "Big", Scenarios: []plan.Scenario{{ID: "SC-1", Title: "Big output", Steps: []plan.Step{
		{ID: "SC-1.1", Kind: plan.KindCLI, Name: "Print a lot", CLI: &plan.CLI{Command: "head", Args: []string{"-c", "50000", "/dev/zero"}}},
	}}}}
	files, _ := Emit(p)
	dir := t.TempDir()
	write(t, dir, files)
	res, err := Run(context.Background(), dir, RunOptions{MaxBody: 1000})
	if err != nil {
		t.Fatal(err)
	}
	resp := res.Report.Scenarios[0].Steps[0].Response
	if resp == nil || !resp.Truncated || len(resp.Stdout) > 1000 {
		t.Fatalf("response: truncated %v, %d bytes", resp != nil && resp.Truncated, len(resp.Stdout))
	}
}

// Review fixes: a fast exit 124 is not a timeout, the step's own PATH finds
// its tool, a command name may hold "=", and a hanging command is stopped.
func TestCLIEdges(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq", "sh", "timeout", "sleep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	bin := t.TempDir()
	for name, script := range map[string]string{"mytool": "#!/bin/sh\necho mine\n", "a=b": "#!/bin/sh\necho odd name\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	one := func(id string, c plan.CLI, ex ...plan.Expect) plan.Scenario {
		return plan.Scenario{ID: id, Title: id, Steps: []plan.Step{{ID: id + ".1", Kind: plan.KindCLI, Name: "Run it", CLI: &c, Expect: ex}}}
	}
	p := &plan.Plan{Schema: plan.Schema, Title: "Edges", Vars: []plan.Var{{Name: "bin", Value: bin}}, Scenarios: []plan.Scenario{
		one("SC-1", plan.CLI{Command: "sh", Args: []string{"-c", "exit 124"}}, plan.Expect{Subject: "exit_code", Op: "equals", Value: raw(`124`)}),
		one("SC-2", plan.CLI{Command: "mytool", Env: []plan.Pair{{Name: "PATH", Value: "{{bin}}:/usr/bin:/bin"}}}, plan.Expect{Subject: "stdout", Op: "equals", Value: raw(`"mine\n"`)}),
		one("SC-3", plan.CLI{Command: "{{bin}}/a=b"}, plan.Expect{Subject: "stdout", Op: "equals", Value: raw(`"odd name\n"`)}),
		one("SC-4", plan.CLI{Command: "sleep", Args: []string{"5"}}),
	}}
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	dir := t.TempDir()
	write(t, dir, files)
	t.Setenv("PROOFSTACK_TIMEOUT", "1")
	res, err := Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{run.Passed, run.Passed, run.Passed, run.Errored} {
		s := res.Report.Scenarios[i].Steps[0]
		if s.Status != want {
			t.Errorf("%s: %s, want %s (%s) %+v", s.ID, s.Status, want, s.Error, s.Response)
		}
	}
	if s := res.Report.Scenarios[3].Steps[0]; !strings.Contains(s.Error, "ran longer than 1 seconds") {
		t.Errorf("timeout error: %q", s.Error)
	}
}

// A check on a subject the step's kind doesn't have is a gap at emit time.
func TestCLISubjectGaps(t *testing.T) {
	p := &plan.Plan{Schema: plan.Schema, Title: "Gaps", Scenarios: []plan.Scenario{{ID: "SC-1", Title: "Mixed", Steps: []plan.Step{
		{ID: "SC-1.1", Kind: plan.KindHTTP, Name: "Get", Request: &plan.Request{Method: "GET", URL: "http://x"},
			Expect: []plan.Expect{{Subject: "stdout", Op: "is_empty"}}},
		{ID: "SC-1.2", Kind: plan.KindCLI, Name: "Run", CLI: &plan.CLI{Command: "true"},
			Expect:  []plan.Expect{{Subject: "status", Op: "equals", Value: raw(`200`)}, {Subject: "text", Op: "is_empty"}},
			Capture: []plan.Capture{{Name: "out", Subject: "text"}}},
		{ID: "SC-1.3", Kind: plan.KindWait, Name: "Wait", Wait: &plan.Wait{Step: "SC-1.2", TimeoutMs: 100, IntervalMs: 10},
			Expect: []plan.Expect{{Subject: "header", Name: "X", Op: "exists"}}},
	}}}}
	_, gaps := Emit(p)
	var got []string
	for _, g := range gaps {
		got = append(got, g.Step+": "+g.Message)
	}
	want := []string{"SC-1.1: a http step has no stdout to check", "SC-1.2: a cli step has no status to check", "SC-1.3: a cli step has no header to check"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("gaps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

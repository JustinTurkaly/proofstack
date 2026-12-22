package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/record"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
	"github.com/JustinTurkaly/proofstack/formats/test/xcuitest"
)

// backends are the test formats this build can write, read and run.
var backends = map[string]backend.Backend{
	"hurl": hurl.Backend{},
	"curl": curl.Backend{},

	"xcuitest": xcuitest.Backend{},
}

// testFormats is the names of the backends, in the order help shows them.
var testFormats = []string{"hurl", "curl", "xcuitest"}

// errNoTests means a folder holds no tests of any format.
var errNoTests = errors.New("no tests (.hurl files, curl .sh scripts or a plugin's files)")

// testFormat checks a --to, --from or --format value: a built-in back end,
// or else a plugin named proofstack-NAME on PATH.
func testFormat(name string) (backend.Backend, error) {
	if b, ok := backends[name]; ok {
		return b, nil
	}
	p, err := plugin.Find(context.Background(), name)
	if errors.Is(err, plugin.ErrNotFound) {
		return nil, badInput("this build knows "+strings.Join(testFormats, ", ")+
			", and a plugin is an executable named "+plugin.Prefix+name+" on PATH (proofstack formats lists them)",
			"unknown test format %q", name)
	}
	return p, err
}

// folderFormat tells which back end wrote a test folder. A plugin's
// folder names its format in plugin.FormatFile.
func folderFormat(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if b, err := os.ReadFile(filepath.Join(dir, plugin.FormatFile)); err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	if xcuitest.Is(dir) {
		return "xcuitest", nil
	}
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".hurl" {
			return "hurl", nil
		}
	}
	if _, err := curl.Scripts(dir); err == nil {
		return "curl", nil
	}
	return "", fmt.Errorf("%w in %s", errNoTests, dir)
}

// readTestPlan reads a test folder of any format into Plan IR. from names
// the format; "" means find it from the files.
func readTestPlan(dir, from string) (*plan.Plan, error) {
	if from == "" {
		var err error
		if from, err = folderFormat(dir); err != nil {
			return nil, err
		}
	}
	b, err := testFormat(from)
	if err != nil {
		return nil, err
	}
	return b.Read(dir)
}

// folderRun is a finished run of a test folder, whatever its format.
type folderRun struct {
	report *run.Report
	plan   *plan.Plan
	err    error // the run itself could not finish, as a CLI error
	// shotsDir holds the browser tests' screenshots when the run is
	// recorded (run --record).
	shotsDir string
	// secrets are the secret variables' values, to mask what the tests wrote.
	secrets []string
}

// recordDir, when set, asks a back end that can to take a screenshot after
// each browser step, into that folder (see record.ReadShots).
// vars set or override variables, such as the outputs envstack ensure
// printed.
//
// Ctrl-C or a stop ends the run and what it started: a speed step's program
// runs in a group of its own, so the terminal's Ctrl-C doesn't reach it. A
// second one ends proofstack at once.
func runFolder(dir, varsFile, commit, recordDir string, vars map[string]string) (*folderRun, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	out, err := runFolderIn(ctx, dir, varsFile, commit, recordDir, vars)
	if ctx.Err() != nil {
		return nil, &cliError{Code: 2, Message: "the run was stopped before it finished", Fix: "run it again"}
	}
	return out, err
}

func runFolderIn(ctx context.Context, dir, varsFile, commit, recordDir string, vars map[string]string) (*folderRun, error) {
	format, err := folderFormat(dir)
	if err != nil {
		return nil, err
	}
	switch format {
	case "hurl":
	case "curl":
		return runCurl(ctx, dir, varsFile, commit, vars)
	default:
		return runPlugin(ctx, dir, format, varsFile, commit, recordDir, vars)
	}
	res, err := hurl.Run(ctx, dir, hurl.RunOptions{VarsFile: varsFile, Commit: commit, Vars: vars})
	if err != nil {
		return nil, err
	}
	out := &folderRun{report: res.Report, plan: res.Plan, secrets: res.Secrets}
	// Hurl exits 0 when every check passed, 3 on a runtime error and 4 when
	// a check failed.
	switch res.HurlExit {
	case 0, 3, 4:
	default:
		out.err = &cliError{Code: 2, Message: fmt.Sprintf("hurl exited %d: %s", res.HurlExit, firstNonEmpty(res.Stderr)),
			Fix: "check the .hurl files with hurl --test FILE, then run again"}
	}
	return out, nil
}

func runCurl(ctx context.Context, dir, varsFile, commit string, vars map[string]string) (*folderRun, error) {
	res, err := curl.Run(ctx, dir, curl.RunOptions{VarsFile: varsFile, Commit: commit, Vars: vars})
	if err != nil {
		return nil, err
	}
	out := &folderRun{report: res.Report, plan: res.Plan, secrets: res.Secrets}
	// The scripts exit 0 when every step passed and 1 when one did not;
	// 3 means a tool is missing, anything else is a broken script.
	switch res.Exit {
	case 0, 1:
	case 3:
		out.err = &cliError{Code: 3, Message: firstNonEmpty(res.Stderr), Fix: "install bash, curl and jq and make sure they are on PATH"}
	default:
		out.err = &cliError{Code: 2, Message: fmt.Sprintf("a curl test script exited %d: %s", res.Exit, firstNonEmpty(res.Stderr)),
			Fix: "emit the scripts again from the plan, then run again"}
	}
	return out, nil
}

// runPlugin runs a plugin's folder. Proofstack resolves the variables the
// same way as for the built-ins, and masks the secret ones in the report,
// since the plugin is not told which are secret.
func runPlugin(ctx context.Context, dir, format, varsFile, commit, recordDir string, extra map[string]string) (*folderRun, error) {
	b, err := testFormat(format)
	if err != nil {
		return nil, err
	}
	p, err := b.Read(dir)
	if err != nil {
		return nil, err
	}
	if varsFile == "" {
		varsFile = plan.VarsFile(dir)
	}
	vars, err := plan.ResolveVars(p, varsFile, extra, run.SecretName)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	var secrets []string
	for _, v := range vars {
		values[v.Name] = v.Value
		if v.Secret {
			secrets = append(secrets, v.Value)
		}
	}
	if recordDir == "" {
		// Not recording: a value left in the shell must not turn it on.
		restore := setEnv(map[string]string{record.EnvRecordDir: "", record.EnvSecretVars: ""})
		defer restore()
	} else {
		// The plugin is told where screenshots go and which values to hide
		// in them. Names only: it has the values already. Always an array,
		// so a plan without secrets sends [] rather than null.
		names := []string{}
		for _, v := range vars {
			if v.Secret {
				names = append(names, v.Name)
			}
		}
		js, err := json.Marshal(names)
		if err != nil {
			return nil, err
		}
		restore := setEnv(map[string]string{record.EnvRecordDir: recordDir, record.EnvSecretVars: string(js)})
		defer restore()
	}
	r, err := b.Run(ctx, dir, values)
	if errors.Is(err, xcuitest.ErrNoResults) {
		return nil, badInput("run the UI tests on a Mac, save their results with "+xcuitest.Exporter+", and copy its "+xcuitest.Results+" folder here", "%v", err)
	}
	if err != nil {
		return nil, err
	}
	if err := run.NewMasker(secrets).Report(r); err != nil {
		return nil, err
	}
	if commit != "" && r.Commit != "" && !strings.HasPrefix(r.Commit, commit) && !strings.HasPrefix(commit, r.Commit) {
		return nil, badInput("run the tests again at the commit you want to prove, or leave --commit out", "the results are from commit %s, not %s", r.Commit, commit)
	}
	if commit != "" {
		r.Commit = commit
	}
	return &folderRun{report: r, plan: p, secrets: secrets}, nil
}

// setEnv sets environment variables for this process, and the programs it
// starts, until the returned func puts them back.
func setEnv(vars map[string]string) func() {
	type old struct {
		value string
		set   bool
	}
	saved := map[string]old{}
	for k, v := range vars {
		prev, ok := os.LookupEnv(k)
		saved[k] = old{prev, ok}
		os.Setenv(k, v)
	}
	return func() {
		for k, o := range saved {
			if o.set {
				os.Setenv(k, o.value)
			} else {
				os.Unsetenv(k)
			}
		}
	}
}

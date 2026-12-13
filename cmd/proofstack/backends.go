package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

// testFormats are the back ends this build can write, read and run.
var testFormats = []string{"hurl", "curl"}

// errNoTests means a folder holds no tests of any format.
var errNoTests = errors.New("no tests (.hurl files or curl .sh scripts)")

// testFormat checks a --to or --from value.
func testFormat(name string) error {
	for _, f := range testFormats {
		if name == f {
			return nil
		}
	}
	return badInput("this build knows "+strings.Join(testFormats, " and "), "unknown test format %q", name)
}

// folderFormat tells which back end wrote a test folder.
func folderFormat(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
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
	if from == "curl" {
		return curl.ReadPlan(dir)
	}
	return hurl.ReadPlan(dir)
}

// gap is one thing a back end can't express, for emit's output.
type gap struct {
	Scenario string `json:"scenario"`
	Step     string `json:"step,omitempty"`
	Message  string `json:"message"`
}

func (g gap) String() string {
	where := g.Scenario
	if g.Step != "" {
		where = g.Step
	}
	return where + ": " + g.Message
}

// outFile is one file emit writes.
type outFile struct {
	name string
	data []byte
	exec bool
}

func emitTo(format string, p *plan.Plan) ([]outFile, []gap) {
	var files []outFile
	gaps := []gap{}
	if format == "curl" {
		fs, gs := curl.Emit(p)
		for _, f := range fs {
			files = append(files, outFile{f.Name, f.Data, f.Exec})
		}
		for _, g := range gs {
			gaps = append(gaps, gap(g))
		}
		return files, gaps
	}
	fs, gs := hurl.Emit(p)
	for _, f := range fs {
		files = append(files, outFile{name: f.Name, data: f.Data})
	}
	for _, g := range gs {
		gaps = append(gaps, gap(g))
	}
	return files, gaps
}

// folderRun is a finished run of a test folder, whatever its format.
type folderRun struct {
	report *run.Report
	plan   *plan.Plan
	err    error // the run itself could not finish, as a CLI error
}

func runFolder(dir, varsFile, commit string) (*folderRun, error) {
	format, err := folderFormat(dir)
	if err != nil {
		return nil, err
	}
	if format == "curl" {
		res, err := curl.Run(context.Background(), dir, curl.RunOptions{VarsFile: varsFile, Commit: commit})
		if err != nil {
			return nil, err
		}
		out := &folderRun{report: res.Report, plan: res.Plan}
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
	res, err := hurl.Run(context.Background(), dir, hurl.RunOptions{VarsFile: varsFile, Commit: commit})
	if err != nil {
		return nil, err
	}
	out := &folderRun{report: res.Report, plan: res.Plan}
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

// reviewPlan loads the plan page's model for a test folder. The page draws
// each request the same way whatever runs it, so a curl folder is shown
// through its Plan IR written out as Hurl in a temporary folder.
func reviewPlan(dir string) (*hurl.Plan, error) {
	format, err := folderFormat(dir)
	if err != nil {
		return nil, err
	}
	if format == "hurl" {
		return hurl.LoadPlan(dir)
	}
	ir, err := curl.ReadPlan(dir)
	if err != nil {
		return nil, err
	}
	files, gaps := hurl.Emit(ir)
	if len(gaps) > 0 {
		return nil, badInput("review this plan from its Plan IR (proofstack read) until the plan page can draw these steps",
			"the plan page cannot draw %s", gaps[0])
	}
	tmp, err := os.MkdirTemp("", "proofstack-review-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	scripts := map[string]string{} // emitted .hurl name -> the folder's script
	for i, f := range files {
		if err := os.WriteFile(filepath.Join(tmp, f.Name), f.Data, 0o600); err != nil {
			return nil, err
		}
		if i < len(ir.Scenarios) {
			if src := ir.Scenarios[i].Source; src != nil {
				scripts[f.Name] = filepath.Base(src.File)
			}
		}
	}
	if vf := plan.VarsFile(dir); vf != "" {
		if b, err := os.ReadFile(vf); err == nil {
			if err := os.WriteFile(filepath.Join(tmp, "vars.env"), b, 0o600); err != nil {
				return nil, err
			}
		}
	}
	p, err := hurl.LoadPlan(tmp)
	if err != nil {
		return nil, err
	}
	p.Dir = filepath.ToSlash(dir)
	for i := range p.Scenarios {
		if s, ok := scripts[p.Scenarios[i].File]; ok {
			p.Scenarios[i].File = s
		}
	}
	return p, nil
}

package curl

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// ErrNoTests means a folder has no curl test scripts.
var ErrNoTests = errors.New("no curl test scripts (.sh)")

// ErrEdited means a script no longer matches its own "# plan:" lines.
var ErrEdited = errors.New("was changed by hand")

// ErrBadScript means a test script could not be read back into Plan IR.
var ErrBadScript = errors.New("cannot read a curl test script")

// marker opens every script Emit writes; other .sh files in the folder,
// such as a seed or setup helper, are left alone.
const marker = "\n# Proofstack curl test,"

// Scripts lists a folder's test scripts, sorted: the .sh files Emit wrote.
func Scripts(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sh") && e.Name() != Runtime && isTest(filepath.Join(dir, e.Name())) {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("%w in %s", ErrNoTests, dir)
	}
	return files, nil
}

func isTest(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 128)
	n, _ := f.Read(head)
	return bytes.Contains(head[:n], []byte(marker))
}

// ReadPlan reads a folder of curl test scripts, and proofstack.json if
// present, into Plan IR. Each script must still be exactly what Emit wrote
// for its "# plan:" lines, so the plan read back is the plan that runs.
// A source-only folder reads as the scripts it makes would.
func ReadPlan(dir string) (*plan.Plan, error) {
	p, _, err := readFolder(dir)
	return p, err
}

// readFolder is ReadPlan that also returns the scripts and runtime a
// source-only folder makes; other folders have theirs on disk.
func readFolder(dir string) (*plan.Plan, []File, error) {
	var made []File
	var err error
	if IsSourceOnly(dir) {
		if made, err = makeScripts(dir); err != nil {
			return nil, nil, err
		}
	}
	p, err := readScripts(dir, made)
	return p, made, err
}

// readScripts reads the scripts in made, or the ones saved in dir when
// there are none.
func readScripts(dir string, made []File) (*plan.Plan, error) {
	files := made
	if files == nil {
		names, err := Scripts(dir)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			files = append(files, File{Name: name, Data: b})
		}
	}
	m, err := plan.ReadMeta(dir)
	if err != nil {
		return nil, err
	}
	p := &plan.Plan{Schema: plan.Schema, Title: m.Title, Ticket: m.Ticket, Spec: m.Spec, Target: m.Target, Vars: m.Vars, Groups: m.Groups}
	if p.Title == "" {
		p.Title = filepath.Base(filepath.Clean(dir))
	}
	if p.Vars == nil {
		if f := plan.VarsFile(dir); f != "" {
			if vars, err := plan.ReadVarsFile(f); err == nil {
				for _, kv := range vars {
					p.Vars = append(p.Vars, plan.Var{Name: kv[0], Value: kv[1]})
				}
			}
		}
	}
	for _, f := range files {
		if f.Name == Runtime {
			continue
		}
		sc, err := readScenario(f.Name, f.Data)
		switch {
		case errors.Is(err, ErrEdited):
			return nil, err
		case err != nil:
			return nil, fmt.Errorf("%w: %w", ErrBadScript, err)
		}
		p.Scenarios = append(p.Scenarios, *sc)
	}
	m.ApplyRequires(p)
	return p, nil
}

func readScenario(name string, data []byte) (*plan.Scenario, error) {
	var sc *plan.Scenario
	var lines []int
	kind, kindLine, scLine := "", 0, 0
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for n := 1; s.Scan(); n++ {
		l := s.Text()
		switch {
		case strings.HasPrefix(l, "# scenario: "):
			kind, kindLine = "scenario", n
		case strings.HasPrefix(l, "# step: "):
			kind, kindLine = "step", n
		case strings.HasPrefix(l, "# plan: ") && kind != "":
			raw := []byte(strings.TrimPrefix(l, "# plan: "))
			if kind == "scenario" {
				sc, scLine = &plan.Scenario{}, kindLine
				if err := json.Unmarshal(raw, sc); err != nil {
					return nil, fmt.Errorf("%s:%d: %w", name, n, err)
				}
			} else {
				if sc == nil {
					return nil, fmt.Errorf("%s:%d: a step comes before its scenario", name, kindLine)
				}
				var st plan.Step
				if err := json.Unmarshal(raw, &st); err != nil {
					return nil, fmt.Errorf("%s:%d: %w", name, n, err)
				}
				sc.Steps = append(sc.Steps, st)
				lines = append(lines, kindLine)
			}
			kind = ""
		}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if sc == nil {
		return nil, fmt.Errorf("%s: no \"# scenario:\" and \"# plan:\" lines; is it a Proofstack curl test?", name)
	}
	if want, gaps := emitScenario(*sc); len(gaps) > 0 || !bytes.Equal(want, data) {
		return nil, fmt.Errorf("%s %w: change the plan and emit again", name, ErrEdited)
	}
	sc.Source = &plan.Source{File: name, Line: scLine}
	for i := range sc.Steps {
		sc.Steps[i].Source = &plan.Source{File: name, Line: lines[i]}
	}
	return sc, nil
}

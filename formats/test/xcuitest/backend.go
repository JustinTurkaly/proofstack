// Package xcuitest proves a native app's screens. A Swift UI test takes the
// plan's app steps and records what each one saw; the Mac that ran it saves
// the results as plain files, and Run reads those on any machine.
package xcuitest

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// The files in a folder of this format, beside proofstack.json.
const (
	PlanFile = "xcuitest.json" // the plan; the Swift tests live in the app's own project
	Helper   = "ProofstackSteps.swift"
	Exporter = "export-results.sh"
	Results  = "results" // what Exporter saves
)

//go:embed ProofstackSteps.swift
var helper []byte

//go:embed export-results.sh
var exporter []byte

// Backend is Xcode UI tests as a backend.Backend.
type Backend struct{}

var _ backend.Backend = Backend{}

// Name is the format's name.
func (Backend) Name() string { return "xcuitest" }

// Caps is what app steps can check. The Mac's part can't run in the
// conformance suite, so it holds only the reading of results.
func (Backend) Caps() plan.Caps {
	return plan.Caps{Kinds: []string{plan.KindApp}, Subjects: []string{"shown"}, Ops: expect.Ops, Features: []string{"not"}}
}

// Emit writes the plan, the Swift helper the tests record with, and the
// script that saves their results.
func (Backend) Emit(p *plan.Plan) ([]backend.File, []backend.Gap) {
	var gaps []backend.Gap
	out := *p
	out.Scenarios = nil
	for _, sc := range p.Scenarios {
		var g []backend.Gap
		for _, st := range sc.Steps {
			if st.Kind != plan.KindApp {
				g = append(g, backend.Gap{Scenario: sc.ID, Step: st.ID, Message: fmt.Sprintf("a %s step can't run inside an app's UI test; give it a plan of its own", st.Kind)})
			}
		}
		if len(g) > 0 {
			gaps = append(gaps, g...)
			continue
		}
		sc.Source = nil
		out.Scenarios = append(out.Scenarios, sc)
	}
	meta := plan.MetaOf(p)
	out.Vars, out.Blocks, out.Groups = meta.Vars, nil, nil
	return []backend.File{
		{Name: PlanFile, Data: indent(out)},
		{Name: Helper, Data: helper},
		{Name: Exporter, Data: exporter, Exec: true},
		{Name: plan.MetaFile, Data: indent(meta)},
	}, gaps
}

func indent(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return b.Bytes()
}

// Is says whether dir is a folder of this format.
func Is(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, PlanFile))
	return err == nil
}

// Read reads the folder's plan.
func (Backend) Read(dir string) (*plan.Plan, error) {
	b, err := os.ReadFile(filepath.Join(dir, PlanFile))
	if err != nil {
		return nil, err
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", PlanFile, err)
	}
	if errs := plan.Check(&p); len(errs) > 0 {
		return nil, fmt.Errorf("%s: %s %s (%s)", PlanFile, errs[0].Path, errs[0].Message, errs[0].Fix)
	}
	m, err := plan.ReadMeta(dir)
	if err != nil {
		return nil, err
	}
	p.Groups = m.Groups
	return &p, nil
}

// ErrNoResults means the tests' results aren't in the folder yet.
var ErrNoResults = errors.New("no results to read")

// ErrWrongResults means the results can't prove the commit asked for.
var ErrWrongResults = errors.New("these results can't prove this commit")

type commitKey struct{}

// WithCommit has Run refuse results that aren't from commit.
func WithCommit(ctx context.Context, commit string) context.Context {
	return context.WithValue(ctx, commitKey{}, commit)
}

func commit(ctx context.Context) string { c, _ := ctx.Value(commitKey{}).(string); return c }

// Run reads the results the Mac saved into the folder.
func (b Backend) Run(ctx context.Context, dir string, _ map[string]string) (*run.Report, error) {
	p, err := b.Read(dir)
	if err != nil {
		return nil, err
	}
	res, err := readResults(filepath.Join(dir, Results))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s isn't there", ErrNoResults, filepath.Join(dir, Results))
	}
	if err != nil {
		return nil, err
	}
	if want := commit(ctx); want != "" {
		switch {
		case res.Commit == "":
			return nil, fmt.Errorf("%w: they don't say which commit they are from; run %s inside the repo", ErrWrongResults, Exporter)
		case !strings.HasPrefix(res.Commit, want) && !strings.HasPrefix(want, res.Commit):
			return nil, fmt.Errorf("%w: they are from commit %s, not %s", ErrWrongResults, res.Commit, want)
		case res.Dirty:
			return nil, fmt.Errorf("%w: files were changed since commit %s when they were saved", ErrWrongResults, res.Commit)
		}
	}
	return report(p, res), nil
}

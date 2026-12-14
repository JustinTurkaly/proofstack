package curl

import (
	"context"
	"fmt"
	"slices"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
)

// File and Gap are the shared back end types.
type (
	File = backend.File
	Gap  = backend.Gap
)

// Backend is curl as a backend.Backend.
type Backend struct{}

var _ backend.Backend = Backend{}

// Name is the format's name.
func (Backend) Name() string { return "curl" }

// Caps is what Emit writes and the runtime checks. The conformance suite
// holds every claim here to account.
func (Backend) Caps() plan.Caps {
	return sqlrun.WithSQL(plan.Caps{
		Kinds:    []string{plan.KindHTTP, plan.KindCLI, plan.KindWait, plan.KindNative},
		Subjects: []string{"status", "header", "json", "text", "duration", "exit_code", "stdout", "stderr"},
		Ops:      sortedKeys(knownOps),
		Types:    sortedKeys(knownTypes),
		Captures: []string{"json", "header", "status", "text", "duration", "exit_code", "stdout", "stderr"},
		Features: []string{"not", "retry"},
	})
}

// Emit writes bash scripts and their runtime.
func (Backend) Emit(p *plan.Plan) ([]File, []Gap) { return Emit(p) }

// Read parses the scripts.
func (Backend) Read(dir string) (*plan.Plan, error) { return ReadPlan(dir) }

// Run runs the scripts. Exit 1 means a step did not pass, which is a result.
func (Backend) Run(ctx context.Context, dir string, vars map[string]string) (*run.Report, error) {
	res, err := Run(ctx, dir, RunOptions{Vars: vars})
	if err != nil {
		return nil, err
	}
	if res.Exit == 3 {
		return res.Report, fmt.Errorf("%w: %s", ErrNoTools, res.Stderr)
	}
	if res.Exit > 1 {
		return res.Report, fmt.Errorf("a script exited %d: %s", res.Exit, res.Stderr)
	}
	return res.Report, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

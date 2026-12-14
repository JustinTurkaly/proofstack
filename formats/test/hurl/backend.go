package hurl

import (
	"context"
	"fmt"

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

// Backend is Hurl as a backend.Backend.
type Backend struct{}

var _ backend.Backend = Backend{}

// Name is the format's name.
func (Backend) Name() string { return "hurl" }

// Caps is what Emit writes and Hurl runs. The conformance suite holds
// every claim here to account.
func (Backend) Caps() plan.Caps {
	return sqlrun.WithSQL(plan.Caps{
		Kinds:    []string{plan.KindHTTP, plan.KindNative},
		Subjects: []string{"status", "header", "json", "text", "duration", "native"},
		Ops: []string{"equals", "contains", "starts_with", "ends_with", "matches", "exists",
			"less_than", "greater_than", "at_most", "at_least", "is_empty", "count", "is_type", "native"},
		Types:    []string{"string", "integer", "float", "number", "boolean", "collection"},
		Captures: []string{"json", "header", "native"},
		Features: []string{"not", "retry"},
	})
}

// Emit writes .hurl files.
func (Backend) Emit(p *plan.Plan) ([]File, []Gap) { return Emit(p) }

// Read parses .hurl files.
func (Backend) Read(dir string) (*plan.Plan, error) { return ReadPlan(dir) }

// Run runs a folder with Hurl. Exit 3 (a request failed) and 4 (a check
// failed) are results, not errors.
func (Backend) Run(ctx context.Context, dir string, vars map[string]string) (*run.Report, error) {
	res, err := Run(ctx, dir, RunOptions{Vars: vars})
	if err != nil {
		return nil, err
	}
	switch res.HurlExit {
	case 0, 3, 4:
		return res.Report, nil
	}
	return res.Report, fmt.Errorf("hurl exited %d: %s", res.HurlExit, res.Stderr)
}

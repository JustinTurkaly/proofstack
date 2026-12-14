// Package core ties the three models together.
package core

import (
	"encoding/json"
	"fmt"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/schema"
)

// Validate checks any Spec, Plan or Run IR document: first against its
// JSON Schema, then, if that passes, for problems only the model can see.
func Validate(doc []byte) ([]schema.Error, error) {
	errs, err := schema.Validate(doc)
	if err != nil || len(errs) > 0 {
		return errs, err
	}
	var head struct {
		Schema string `json:"schema"`
	}
	_ = json.Unmarshal(doc, &head)
	switch head.Schema {
	case spec.Schema:
		var d spec.Doc
		if err := json.Unmarshal(doc, &d); err != nil {
			return nil, err
		}
		return spec.Check(&d), nil
	case plan.Schema:
		var p plan.Plan
		if err := json.Unmarshal(doc, &p); err != nil {
			return nil, err
		}
		return plan.Check(&p), nil
	case run.Schema:
		var r run.Report
		if err := json.Unmarshal(doc, &r); err != nil {
			return nil, err
		}
		return run.Check(&r), nil
	case replay.Schema:
		var r replay.Replay
		if err := json.Unmarshal(doc, &r); err != nil {
			return nil, err
		}
		return replay.Check(&r), nil
	}
	return nil, fmt.Errorf("unknown schema %q", head.Schema)
}

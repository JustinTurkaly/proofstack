package run

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/schema"
)

// Check finds problems the schema can't see: repeated ids and a summary
// that doesn't match the steps.
func Check(r *Report) []schema.Error {
	var errs []schema.Error
	seen := map[string]bool{}
	var got Summary
	for i, sc := range r.Scenarios {
		for j, st := range sc.Steps {
			if seen[st.ID] {
				errs = append(errs, schema.Error{Path: fmt.Sprintf("$.scenarios[%d].steps[%d].id", i, j),
					Message: fmt.Sprintf("%q appears twice", st.ID), Fix: "report each step once"})
			}
			seen[st.ID] = true
			switch st.Status {
			case Passed:
				got.Passed++
			case Failed:
				got.Failed++
			case Skipped:
				got.Skipped++
			case Errored:
				got.Errored++
			}
		}
	}
	if got != r.Summary {
		errs = append(errs, schema.Error{Path: "$.summary",
			Message: fmt.Sprintf("says %+v, but the steps add up to %+v", r.Summary, got), Fix: "count the steps by status"})
	}
	return errs
}

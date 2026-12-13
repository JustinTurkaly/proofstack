package spec

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/schema"
)

// Check finds problems the schema can't see: repeated ids and scenarios
// that cover a requirement the document doesn't have.
func Check(d *Doc) []schema.Error {
	var errs []schema.Error
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	seen := map[string]string{}
	use := func(id, path string) {
		if prev, dup := seen[id]; dup {
			add(path, fmt.Sprintf("%q is already used at %s", id, prev), "give each requirement and scenario its own id")
			return
		}
		seen[id] = path
	}
	reqs := map[string]bool{}
	for i, r := range d.Requirements {
		use(r.ID, fmt.Sprintf("$.requirements[%d].id", i))
		reqs[r.ID] = true
	}
	for i, sc := range d.Scenarios {
		use(sc.ID, fmt.Sprintf("$.scenarios[%d].id", i))
		if len(d.Requirements) == 0 {
			continue // Gherkin-only documents have no separate requirements
		}
		for j, c := range sc.Covers {
			if !reqs[c] {
				add(fmt.Sprintf("$.scenarios[%d].covers[%d]", i, j), fmt.Sprintf("%q is not a requirement in this document", c),
					"cover an existing requirement id, or add the requirement")
			}
		}
	}
	return errs
}

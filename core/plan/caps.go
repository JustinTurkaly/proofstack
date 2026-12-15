package plan

import (
	"encoding/json"
	"sort"
)

// Caps says what a back end can write and run. Each list holds names from
// the Plan IR: step kinds, expect subjects and operators, is_type values,
// capture subjects, and the features "not" and "retry".
type Caps struct {
	Kinds    []string `json:"kinds"`
	Subjects []string `json:"subjects"`
	Ops      []string `json:"ops"`
	Types    []string `json:"types,omitempty"`
	Captures []string `json:"captures,omitempty"`
	Features []string `json:"features,omitempty"`
}

// Claims lists what the caps claim, one name each, such as "kind http" or
// "op count", sorted.
func (c Caps) Claims() []string {
	var out []string
	for _, g := range []struct {
		prefix string
		names  []string
	}{{"kind", c.Kinds}, {"subject", c.Subjects}, {"op", c.Ops}, {"type", c.Types}, {"capture", c.Captures}, {"feature", c.Features}} {
		for _, n := range g.names {
			out = append(out, g.prefix+" "+n)
		}
	}
	sort.Strings(out)
	return out
}

// Uses lists the claims a scenario needs, in the same form as Claims.
// A native step also needs "native <format>", which only that format has.
func Uses(sc Scenario) []string {
	set := map[string]bool{}
	for _, st := range sc.Steps {
		set["kind "+st.Kind] = true
		if st.Native != nil {
			set["native "+st.Native.Format] = true
		}
		if st.Retry != nil {
			set["feature retry"] = true
		}
		if st.Eventually != nil {
			set["feature eventually"] = true
		}
		for _, e := range st.Expect {
			set["subject "+e.Subject] = true
			set["op "+e.Op] = true
			if e.Not {
				set["feature not"] = true
			}
			if e.Op == "is_type" {
				var t string
				if json.Unmarshal(e.Value, &t) == nil {
					set["type "+t] = true
				}
			}
		}
		for _, c := range st.Capture {
			set["capture "+c.Subject] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

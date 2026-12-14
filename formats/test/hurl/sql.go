package hurl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// Hurl only sends HTTP requests, so a sql step lives in the .hurl file as a
// comment block that Hurl skips and Proofstack runs between the requests:
//
//	# @step S-2 covers=R2
//	# The campaign row is saved
//	# @sql
//	# {
//	#   "sql": {"connection": "db", "query": "select ..."},
//	#   "expect": [{"subject": "row_count", "op": "equals", "value": 1}]
//	# }
//	# @end
//
// A seed step is a block the same way, opened with "# @seed" and holding
// {"seed": {...}}.
//
// The file stays the source of truth: edit the block and the plan changes.

const (
	sqlStart  = "# @sql"
	seedStart = "# @seed"
	sqlEnd    = "# @end"
)

// sqlBody is what the block holds: the step's parts other than its id,
// name and covers, which the usual comment lines carry.
type sqlBody struct {
	SQL     *plan.SQL      `json:"sql,omitempty"`
	Seed    *plan.Seed     `json:"seed,omitempty"`
	Expect  []plan.Expect  `json:"expect,omitempty"`
	Capture []plan.Capture `json:"capture,omitempty"`
	Retry   *plan.Retry    `json:"retry,omitempty"`
}

func emitSQL(b *bytes.Buffer, st plan.Step) []string {
	start := sqlStart
	if st.Kind == plan.KindSeed {
		if st.Seed == nil {
			return []string{"a seed step needs seed"}
		}
		start = seedStart
	} else if st.SQL == nil {
		return []string{"a sql step needs sql"}
	}
	body, err := json.MarshalIndent(sqlBody{SQL: st.SQL, Seed: st.Seed, Expect: st.Expect, Capture: st.Capture, Retry: st.Retry}, "", "  ")
	if err != nil {
		return []string{err.Error()}
	}
	b.WriteString(start + "\n")
	for _, l := range strings.Split(string(body), "\n") {
		b.WriteString("# " + l + "\n")
	}
	b.WriteString(sqlEnd + "\n")
	return nil
}

// sqlStep is a sql step read from a file, with the line its block starts on.
type sqlStep struct {
	line int // 0-based line of "# @sql"
	meta *idMeta
	step plan.Step
}

// extractSQL finds the sql blocks in a file's lines, blanks them and their
// @step and name lines to "#" so the request parser and the @step lookup
// never see them, and returns them in order.
func extractSQL(file string, src []string) ([]sqlStep, error) {
	var out []sqlStep
	for i := 0; i < len(src); i++ {
		opener := strings.TrimSpace(src[i])
		if opener != sqlStart && opener != seedStart {
			continue
		}
		end := -1
		for j := i + 1; j < len(src); j++ {
			if strings.TrimSpace(src[j]) == sqlEnd {
				end = j
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("%s:%d: a %q block has no %q line", file, i+1, opener, sqlEnd)
		}
		var js strings.Builder
		for _, l := range src[i+1 : end] {
			l = strings.TrimSpace(l)
			l = strings.TrimPrefix(l, "#")
			js.WriteString(l + "\n")
		}
		var body sqlBody
		dec := json.NewDecoder(strings.NewReader(js.String()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			return nil, fmt.Errorf("%s:%d: the %s block is not valid: %v", file, i+1, strings.TrimPrefix(opener, "# @"), err)
		}
		kind := plan.KindSQL
		if opener == seedStart {
			kind = plan.KindSeed
			if body.SQL != nil {
				return nil, fmt.Errorf("%s:%d: a seed block holds seed, not sql", file, i+1)
			}
		} else if body.Seed != nil {
			return nil, fmt.Errorf("%s:%d: a sql block holds sql, not seed", file, i+1)
		}
		st := plan.Step{Kind: kind, SQL: body.SQL, Seed: body.Seed, Expect: body.Expect, Capture: body.Capture, Retry: body.Retry,
			Source: &plan.Source{File: file, Line: i + 1}}
		s := sqlStep{line: i, step: st}
		// The name is the comment line above the block, and the @step line
		// is above that. A hand edit may leave a blank or bare "#" line
		// between them, so walk up over comments until a request line, an
		// @scenario line or the @step itself.
		first := i
		nameAt, stepAt := -1, -1
		for k := i - 1; k >= 0; k-- {
			t := strings.TrimSpace(src[k])
			if t != "" && !strings.HasPrefix(t, "#") {
				break // part of a request
			}
			kind, m, isMeta := parseMetaLine(t, k)
			if isMeta {
				if kind == "step" {
					s.meta, stepAt = &m, k
				}
				break
			}
			if text := strings.TrimSpace(strings.TrimPrefix(t, "#")); text != "" && nameAt < 0 {
				nameAt = k
			}
		}
		switch {
		case stepAt >= 0:
			first = stepAt
			if nameAt >= 0 {
				s.step.Name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(src[nameAt]), "#"))
			}
		case nameAt == i-1:
			// No @step: only the line right above names it, so a
			// scenario's title is never taken for a step's name.
			s.step.Name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(src[nameAt]), "#"))
			first = nameAt
		}
		for x := first; x <= end; x++ {
			src[x] = "#"
		}
		out = append(out, s)
		i = end
	}
	return out, nil
}

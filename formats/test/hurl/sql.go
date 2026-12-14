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
// The file stays the source of truth: edit the block and the plan changes.

const (
	sqlStart = "# @sql"
	sqlEnd   = "# @end"
)

// sqlBody is what the block holds: the step's parts other than its id,
// name and covers, which the usual comment lines carry.
type sqlBody struct {
	SQL     *plan.SQL      `json:"sql"`
	Expect  []plan.Expect  `json:"expect,omitempty"`
	Capture []plan.Capture `json:"capture,omitempty"`
	Retry   *plan.Retry    `json:"retry,omitempty"`
}

func emitSQL(b *bytes.Buffer, st plan.Step) []string {
	if st.SQL == nil {
		return []string{"a sql step needs sql"}
	}
	body, err := json.MarshalIndent(sqlBody{SQL: st.SQL, Expect: st.Expect, Capture: st.Capture, Retry: st.Retry}, "", "  ")
	if err != nil {
		return []string{err.Error()}
	}
	b.WriteString(sqlStart + "\n")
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
		if strings.TrimSpace(src[i]) != sqlStart {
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
			return nil, fmt.Errorf("%s:%d: a %q block has no %q line", file, i+1, sqlStart, sqlEnd)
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
			return nil, fmt.Errorf("%s:%d: the sql block is not valid: %v", file, i+1, err)
		}
		st := plan.Step{Kind: plan.KindSQL, SQL: body.SQL, Expect: body.Expect, Capture: body.Capture, Retry: body.Retry,
			Source: &plan.Source{File: file, Line: i + 1}}
		s := sqlStep{line: i, step: st}
		// The name is the comment line just above the block, and the
		// @step line is just above that.
		first := i
		k := i - 1
		if k >= 0 {
			t := strings.TrimSpace(src[k])
			if _, _, isMeta := parseMetaLine(t, k); !isMeta && strings.HasPrefix(t, "#") && strings.TrimSpace(strings.TrimPrefix(t, "#")) != "" {
				s.step.Name = strings.TrimSpace(strings.TrimPrefix(t, "#"))
				first = k
				k--
			}
		}
		if k >= 0 {
			if kind, m, ok := parseMetaLine(src[k], k); ok && kind == "step" {
				s.meta = &m
				first = k
			}
		}
		for x := first; x <= end; x++ {
			src[x] = "#"
		}
		out = append(out, s)
		i = end
	}
	return out, nil
}

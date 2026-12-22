package sqlrun

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// rowsExpect checks subject rows: the rows a sql or data step read, as
// objects, narrowed by the check's where. The same check means the same
// thing for every store, because a data step's records are rows too.
func rowsExpect(e plan.Expect, rows *Rows, mask *run.Masker) run.ExpectResult {
	res := run.ExpectResult{Subject: "rows", Path: describeRows(e), Op: e.Op}
	if len(e.Value) > 0 {
		res.Expected = mask.JSON(string(e.Value))
	}
	all := rowObjects(rows)
	kept := make([]Record, 0, len(all))
	for _, o := range all {
		if len(fieldDiffs(o, e.Where)) == 0 {
			kept = append(kept, o)
		}
	}
	// found says how many rows the where kept: "2 rows where status = 1".
	found := func(n int) string {
		s := plural(n, "row")
		if len(e.Where) > 0 {
			s += " " + describeWhereFields(e.Where)
		}
		return s
	}
	var passed bool
	switch e.Op {
	case "exists":
		passed = len(kept) > 0
		res.Actual = run.JSONValue(fmt.Sprint(len(kept)))
		if !passed {
			res.Message = fmt.Sprintf("found %s; the read returned %s", found(0), plural(len(all), "row"))
		}
	case "absent":
		passed = len(kept) == 0
		res.Actual = run.JSONValue(fmt.Sprint(len(kept)))
		if !passed {
			res.Message = mask.Text(fmt.Sprintf("found %s, first %s", found(len(kept)), compact(kept[0])))
		}
	case "count", "is_empty":
		list := make([]any, len(kept))
		for i, o := range kept {
			list[i] = map[string]any(o)
		}
		r := expect.Check(e.Op, e.Value, false, list)
		passed = r.Passed
		res.Actual = run.JSONValue(fmt.Sprint(len(kept)))
		if !passed {
			res.Message = "found " + found(len(kept))
		}
	case "match":
		var want map[string]json.RawMessage
		if err := json.Unmarshal(e.Value, &want); err != nil || len(want) == 0 {
			res.Status, res.Message = run.Failed, `match needs an object of fields, such as {"status": "sent"}`
			return res
		}
		cands, base := kept, 0
		if e.Row != nil {
			if *e.Row < 0 || *e.Row >= len(kept) {
				res.Status, res.Message = run.Failed, fmt.Sprintf("found %s, so there is no row %d", found(len(kept)), *e.Row)
				return res
			}
			cands, base = kept[*e.Row:*e.Row+1], *e.Row
		}
		best, bestDiffs := -1, []string(nil)
		for i, o := range cands {
			d := fieldDiffs(o, want)
			if len(d) == 0 {
				passed, best, bestDiffs = true, i, nil
				break
			}
			if best < 0 || len(d) < len(bestDiffs) {
				best, bestDiffs = i, d
			}
		}
		if best >= 0 {
			res.Actual = hideSecretKeys(mask.JSON(compact(cands[best])))
		}
		if !passed {
			if best < 0 {
				res.Message = fmt.Sprintf("found %s to match", found(0))
			} else {
				res.Message = mask.Text(fmt.Sprintf("closest is row %d: %s", base+best, strings.Join(bestDiffs, "; ")))
			}
		}
	case "in_order":
		var want []map[string]json.RawMessage
		if err := json.Unmarshal(e.Value, &want); err != nil || len(want) == 0 {
			res.Status, res.Message = run.Failed, `in_order needs a list of objects, such as [{"event": "joined"}, {"event": "new_msg"}]`
			return res
		}
		var why string
		passed, why = inOrder(kept, want)
		res.Actual = mask.JSON(compact(orderSeen(kept, want)))
		if !passed {
			res.Message = mask.Text("found " + found(len(kept)) + "; " + why)
		}
	default:
		res.Status, res.Message = run.Failed, fmt.Sprintf("%q is not a check on rows; use match, in_order, exists, absent, count or is_empty", e.Op)
		return res
	}
	if e.Not {
		passed = !passed
		res.Message = ""
		if !passed {
			res.Message = "expected this not to hold"
		}
	}
	res.Status = run.Failed
	if passed {
		res.Status, res.Message = run.Passed, ""
	}
	return res
}

// inOrder says whether rows matching each of want come one after another.
// Other rows may stand between them. When they don't, it says which one is
// missing or came too early.
func inOrder(rows []Record, want []map[string]json.RawMessage) (bool, string) {
	next := 0
	for i, w := range want {
		at := -1
		for k := next; k < len(rows); k++ {
			if len(fieldDiffs(rows[k], w)) == 0 {
				at = k
				break
			}
		}
		if at >= 0 {
			next = at + 1
			continue
		}
		name := fmt.Sprintf("number %d, %s,", i+1, compact(w))
		for k := 0; k < next; k++ {
			if len(fieldDiffs(rows[k], w)) == 0 {
				return false, fmt.Sprintf("%s came at row %d, too early to follow number %d", name, k, i)
			}
		}
		return false, name + " never came"
	}
	return true, ""
}

// orderSeen is the rows an in_order check is about, in the order they came,
// each cut to the fields the check names.
func orderSeen(rows []Record, want []map[string]json.RawMessage) []any {
	names := map[string]bool{}
	for _, w := range want {
		for n := range w {
			names[n] = true
		}
	}
	out := []any{}
	for _, r := range rows {
		o := map[string]any{}
		for n := range names {
			if v, ok := field(r, n); ok && v != nil {
				o[n] = v
				if run.SecretName(n) {
					o[n] = run.Masked
				}
			}
		}
		if len(o) == 0 {
			continue
		}
		if len(out) == MaxRows {
			break
		}
		out = append(out, o)
	}
	return out
}

// rowObjects turns rows into one object a row, keyed by column.
func rowObjects(rows *Rows) []Record {
	out := make([]Record, len(rows.Values))
	for i, r := range rows.Values {
		o := Record{}
		for k, c := range rows.Columns {
			if k < len(r) {
				o[c] = r[k]
			}
		}
		out[i] = o
	}
	return out
}

// fieldDiffs says, field by field, where a row differs from the wanted
// values, using equals as every other check does. Names come sorted.
func fieldDiffs(o Record, want map[string]json.RawMessage) []string {
	names := make([]string, 0, len(want))
	for n := range want {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []string
	for _, n := range names {
		got, ok := field(o, n)
		if !ok {
			out = append(out, n+" is missing")
			continue
		}
		if !expect.Check("equals", want[n], false, got).Passed {
			out = append(out, fmt.Sprintf("%s is %s, not %s", n, compact(got), strings.TrimSpace(string(want[n]))))
		}
	}
	return out
}

// describeRows is where a rows check looks, as the page shows it.
func describeRows(e plan.Expect) string {
	var parts []string
	if len(e.Where) > 0 {
		parts = append(parts, describeWhereFields(e.Where))
	}
	if e.Row != nil {
		parts = append(parts, fmt.Sprintf("row %d", *e.Row))
	}
	return strings.Join(parts, ", ")
}

// WhereText is a rows check's where in words: where status = "sent".
func WhereText(w map[string]json.RawMessage) string { return describeWhereFields(w) }

func describeWhereFields(w map[string]json.RawMessage) string {
	names := make([]string, 0, len(w))
	for n := range w {
		names = append(names, n)
	}
	sort.Strings(names)
	for i, n := range names {
		names[i] = n + " = " + strings.TrimSpace(string(w[n]))
	}
	return "where " + strings.Join(names, " and ")
}

func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

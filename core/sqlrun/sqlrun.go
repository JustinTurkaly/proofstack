// Package sqlrun runs sql steps: it connects with a connection string taken
// from a var or the environment, runs the query (read-only unless the step
// sets write), checks the rows against the step's expects and records the
// query and rows in Run IR, size-capped and with secrets masked. The
// connection string itself is never kept anywhere.
package sqlrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Subjects are the expect and capture subjects a sql step has.
var Subjects = []string{"row_count", "row", "column"}

// Limits on what a run keeps of a query's rows. Checks always see every row.
const (
	MaxRows       = 50
	MaxCell       = 200
	MaxScan       = 100_000 // rows read before the query is refused as too big
	QueryTimeout  = 30 * time.Second
	DefaultWaitMs = 1000
)

// ErrNoConnection means the var or environment variable a step names is not set.
var ErrNoConnection = errors.New("no connection string")

// Lookup finds the connection string a step names: the run's vars, then an
// environment variable of that name, then the name in capitals, then
// PROOFSTACK_VAR_<name>.
func Lookup(name string, vars map[string]string) (string, error) {
	if !plan.ConnectionName.MatchString(name) {
		// It may be a connection string pasted in by hand: never echo it.
		return "", errors.New("the connection must name a var (letters, digits and _), not hold a connection string; put the string in that var")
	}
	if v := vars[name]; v != "" {
		return v, nil
	}
	for _, k := range []string{name, strings.ToUpper(name), "PROOFSTACK_VAR_" + name} {
		if v := os.Getenv(k); v != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("%w: set the var %s, or the environment variable %s", ErrNoConnection, name, strings.ToUpper(name))
}

// Secrets lists the parts of a connection string to mask: the whole
// string and its password.
func Secrets(conn string) []string {
	out := []string{conn}
	if u, err := url.Parse(conn); err == nil {
		pws := []string{}
		if u.User != nil {
			if pw, ok := u.User.Password(); ok {
				pws = append(pws, pw)
			}
		}
		if pw := u.Query().Get("password"); pw != "" { // ?password=... form
			pws = append(pws, pw)
		}
		for _, pw := range pws {
			out = append(out, pw, url.QueryEscape(pw), url.PathEscape(pw))
		}
	}
	for _, m := range rePassword.FindAllStringSubmatch(conn, -1) { // key=value form
		v := m[1]
		if strings.HasPrefix(v, "'") {
			v = strings.ReplaceAll(strings.Trim(v, "'"), `\'`, "'")
		}
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Driver says which database a connection string is for.
func Driver(conn string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(conn))
	switch {
	case strings.HasPrefix(c, "postgres://"), strings.HasPrefix(c, "postgresql://"), strings.Contains(c, "host=") || strings.Contains(c, "dbname="):
		return "postgres", nil
	case strings.HasPrefix(c, "sqlite:"), strings.HasPrefix(c, "file:"):
		return "", errors.New("SQLite is not supported yet; Postgres is (a postgres:// connection string)")
	}
	return "", errors.New("the connection string is not a Postgres one; use postgres://user:password@host:port/db")
}

// Rows is what a query gave back.
type Rows struct {
	Columns []string
	Values  [][]any // JSON-ready values: json.Number, float64, string, bool, nil, []any, map[string]any
	// Affected is how many rows a write changed, for a write that returns
	// no rows.
	Affected int
}

// Count is row_count: the rows that came back, or the rows a write changed.
func (r *Rows) Count() int {
	if len(r.Columns) == 0 {
		return r.Affected
	}
	return len(r.Values)
}

// Querier runs one query. The Postgres one is the default; tests swap in
// their own.
type Querier func(ctx context.Context, conn, query string, params []any, write bool) (*Rows, error)

// Step runs a sql step, retrying when it says to, and returns its result
// and the raw values it captured (unmasked, for later steps only).
func Step(ctx context.Context, st plan.Step, vars map[string]string, mask *run.Masker, q Querier) (out run.Step, captured map[string]string) {
	if q == nil {
		q = Postgres
	}
	out = run.Step{ID: st.ID, Name: st.Name}
	start := time.Now()
	defer func() { out.DurationMs = time.Since(start).Milliseconds() }()
	if st.SQL == nil {
		out.Status, out.Error = run.Errored, "a sql step needs a sql field"
		return out, nil
	}
	conn, err := Lookup(st.SQL.Connection, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, err.Error()
		return out, nil
	}
	mask.Add(Secrets(conn)...)
	if _, err := Driver(conn); err != nil {
		out.Status, out.Error = run.Errored, err.Error()
		return out, nil
	}
	params, shown, err := Params(st.SQL.Params, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(err.Error())
		return out, nil
	}
	for i := range shown {
		shown[i] = mask.Text(shown[i])
	}
	keepTrying(ctx, st, &out, func() {
		out.Error, out.Expects, out.Captures, captured = "", nil, nil, nil
		qctx, cancel := context.WithTimeout(ctx, QueryTimeout)
		rows, err := q(qctx, conn, st.SQL.Query, params, st.SQL.Write)
		cancel()
		out.Query = &run.Query{Connection: st.SQL.Connection, Text: mask.Text(st.SQL.Query), Params: shown, Write: st.SQL.Write}
		if err != nil {
			out.Status, out.Error = run.Errored, mask.Text(err.Error())
		} else {
			captured = judge(&out, st, rows, mask)
		}
	})
	return out, captured
}

// keepTrying runs once, then again while the step hasn't passed: up to its
// retry count, or until its eventually time runs out. With eventually it
// records how long it waited; the last try's result is the one kept.
func keepTrying(ctx context.Context, st plan.Step, out *run.Step, once func()) {
	tries, interval := 1, DefaultWaitMs
	var deadline time.Time
	start := time.Now()
	switch {
	case st.Eventually != nil:
		tries = 0 // as many as fit before the deadline
		if st.Eventually.IntervalMs > 0 {
			interval = st.Eventually.IntervalMs
		} else if half := st.Eventually.TimeoutMs / 2; half > 0 && half < interval {
			interval = half // a short timeout still reads more than once
		}
		deadline = start.Add(time.Duration(st.Eventually.TimeoutMs) * time.Millisecond)
	case st.Retry != nil:
		tries += st.Retry.Count
		if st.Retry.IntervalMs > 0 {
			interval = st.Retry.IntervalMs
		}
	}
	wait := time.Duration(interval) * time.Millisecond
	for try := 1; ; try++ {
		out.Tries = try
		once()
		if out.Status == run.Passed || ctx.Err() != nil {
			break
		}
		w := wait
		if deadline.IsZero() {
			if try >= tries {
				break
			}
		} else {
			left := time.Until(deadline)
			if left <= 0 {
				break
			}
			w = min(w, left) // the last read lands at the deadline
		}
		select {
		case <-ctx.Done():
		case <-time.After(w):
		}
	}
	if st.Eventually != nil {
		waited := time.Since(start)
		if out.Tries > 1 {
			out.WaitedMs = waited.Milliseconds()
		}
		if out.Status != run.Passed && out.Error == "" {
			out.Error = fmt.Sprintf("still failing after waiting %s (%s)", waited.Round(100*time.Millisecond), plural(out.Tries, "read"))
		}
	}
}

// judge records the rows in the step's query and runs its expects and,
// when they pass, its captures.
func judge(out *run.Step, st plan.Step, rows *Rows, mask *run.Masker) (captured map[string]string) {
	hideSecretColumns(rows, mask)
	record(out.Query, rows, mask)
	return check(out, st, rows, mask)
}

// check runs a step's expects on its rows and, when they pass, its captures.
func check(out *run.Step, st plan.Step, rows *Rows, mask *run.Masker) (captured map[string]string) {
	out.Status = run.Passed
	for _, e := range st.Expect {
		res := Expect(e, rows, mask)
		if res.Status != run.Passed {
			out.Status = run.Failed
		}
		out.Expects = append(out.Expects, res)
	}
	if out.Status == run.Passed {
		var err error
		out.Captures, captured, err = Capture(st.Capture, rows, mask)
		if err != nil {
			out.Status, out.Error = run.Failed, mask.Text(err.Error())
		}
	}
	return captured
}

var rePassword = regexp.MustCompile(`(?i)\bpassword\s*=\s*('(?:[^'\\]|\\.)*'|[^\s&]+)`)

var reVar = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}`)

// Params fills {{vars}} into a step's params and returns them as values
// for the driver and as text for the run. A string that is exactly one
// {{var}} becomes that var's value; JSON numbers, booleans and null are
// sent as they are.
func Params(raw []json.RawMessage, vars map[string]string) ([]any, []string, error) {
	var vals []any
	var shown []string
	for i, r := range raw {
		var v any
		dec := json.NewDecoder(strings.NewReader(string(r)))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, nil, fmt.Errorf("param %d is not JSON: %v", i+1, err)
		}
		switch x := v.(type) {
		case string:
			var missing []string
			s := reVar.ReplaceAllStringFunc(x, func(m string) string {
				name := reVar.FindStringSubmatch(m)[1]
				val, ok := vars[name]
				if !ok {
					missing = append(missing, name)
				}
				return val
			})
			if len(missing) > 0 {
				return nil, nil, fmt.Errorf("param %d uses {{%s}}, which no var or earlier capture set", i+1, missing[0])
			}
			vals, shown = append(vals, s), append(shown, s)
		case json.Number:
			if n, err := x.Int64(); err == nil {
				vals = append(vals, n)
			} else {
				f, _ := x.Float64()
				vals = append(vals, f)
			}
			shown = append(shown, x.String())
		case nil:
			vals, shown = append(vals, nil), append(shown, run.Null)
		case bool:
			vals, shown = append(vals, x), append(shown, strconv.FormatBool(x))
		default: // arrays and objects go as JSON, for json and jsonb columns
			vals, shown = append(vals, string(r)), append(shown, string(r))
		}
	}
	return vals, shown, nil
}

// subject is the value an expect or capture looks at.
func subject(subj string, row *int, column string, rows *Rows) (any, error) {
	switch subj {
	case "row_count":
		return float64(rows.Count()), nil
	case "column":
		k := indexOf(rows.Columns, column)
		if inside(column, rows) {
			vals := []any{}
			for _, o := range rowObjects(rows) {
				if v, ok := field(o, column); ok {
					vals = append(vals, v)
				}
			}
			return vals, nil
		}
		if k < 0 {
			return nil, fmt.Errorf("the query returned no column %q (it returned %s)", column, columnList(rows.Columns))
		}
		vals := []any{}
		for _, r := range rows.Values {
			vals = append(vals, r[k])
		}
		return vals, nil
	case "row":
		i := 0
		if row != nil {
			i = *row
		}
		if inside(column, rows) {
			if i < 0 || i >= len(rows.Values) {
				return nil, nil
			}
			v, _ := field(rowObjects(rows)[i], column)
			return v, nil
		}
		if column != "" && indexOf(rows.Columns, column) < 0 {
			return nil, fmt.Errorf("the query returned no column %q (it returned %s)", column, columnList(rows.Columns))
		}
		if i < 0 || i >= len(rows.Values) {
			return nil, nil // no such row: checks see null, so exists fails
		}
		if column != "" {
			return rows.Values[i][indexOf(rows.Columns, column)], nil
		}
		obj := map[string]any{}
		for k, c := range rows.Columns {
			obj[c] = rows.Values[i][k]
		}
		return obj, nil
	}
	return nil, fmt.Errorf("a sql step can't check %q; use row_count, row or column", subj)
}

// inside says whether column is a dotted path into a column that holds
// JSON, such as payload.text, rather than a column's own name.
func inside(column string, rows *Rows) bool {
	head, _, dotted := strings.Cut(column, ".")
	k := indexOf(rows.Columns, head)
	if !dotted || k < 0 || indexOf(rows.Columns, column) >= 0 {
		return false
	}
	for _, r := range rows.Values {
		switch r[k].(type) {
		case map[string]any, []any:
			return true
		}
	}
	return false // plain values have nothing inside: the name is a mistake
}

// narrowed is the rows whose fields equal where's values.
func narrowed(rows *Rows, where map[string]json.RawMessage) *Rows {
	if len(where) == 0 {
		return rows
	}
	out := &Rows{Columns: rows.Columns, Values: [][]any{}}
	for i, o := range rowObjects(rows) {
		if len(fieldDiffs(o, where)) == 0 {
			out.Values = append(out.Values, rows.Values[i])
		}
	}
	return out
}

// Expect checks one expect against the rows.
func Expect(e plan.Expect, rows *Rows, mask *run.Masker) run.ExpectResult {
	if e.Subject == "rows" {
		return rowsExpect(e, rows, mask)
	}
	res := run.ExpectResult{Subject: e.Subject, Name: e.Name, Path: describeWhere(e.Row, e.Column), Op: e.Op}
	if len(e.Value) > 0 {
		res.Expected = mask.JSON(string(e.Value))
	}
	val, err := subject(e.Subject, e.Row, e.Column, rows)
	if err != nil {
		res.Status, res.Message = run.Failed, err.Error()
		return res
	}
	r := expect.Check(e.Op, e.Value, e.Not, val)
	res.Status = run.Failed
	if r.Passed {
		res.Status = run.Passed
	}
	res.Message = mask.Text(r.Message)
	if len(r.Actual) > 0 {
		res.Actual = mask.JSON(string(r.Actual))
		if secretWhere(e.Column, rows) && e.Op != "count" && e.Op != "is_empty" {
			res.Actual = run.JSONValue(`"` + run.Masked + `"`)
		}
		if e.Subject == "row" && e.Column == "" {
			res.Actual = hideSecretKeys(res.Actual)
		}
	}
	if i := rowIndex(e.Row); e.Subject == "row" && i >= len(rows.Values) {
		// No such row: say so rather than show a null the table never held.
		res.Actual = nil
		if !r.Passed {
			res.Message = fmt.Sprintf("the query returned %s, so there is no row %d", plural(len(rows.Values), "row"), i)
		}
	}
	if e.Not && res.Message == "" && !r.Passed {
		res.Message = "expected this not to hold"
	}
	return res
}

// describeWhere is the place a check looks, as the page shows it in Path:
// "row 0", "row 0, column status" or "column status".
func describeWhere(row *int, column string) string {
	var parts []string
	if row != nil {
		parts = append(parts, fmt.Sprintf("row %d", *row))
	}
	if column != "" {
		parts = append(parts, "column "+column)
	}
	return strings.Join(parts, ", ")
}

// Capture saves values for later steps. It returns them masked for the run
// and raw for the steps that follow.
func Capture(cs []plan.Capture, rows *Rows, mask *run.Masker) ([]run.Captured, map[string]string, error) {
	var out []run.Captured
	raw := map[string]string{}
	for _, c := range cs {
		rows := narrowed(rows, c.Where)
		val, err := subject(c.Subject, c.Row, c.Column, rows)
		if err != nil {
			return out, raw, fmt.Errorf("capture %s: %v", c.Name, err)
		}
		if val == nil {
			return out, raw, fmt.Errorf("capture %s: the query returned no value there", c.Name)
		}
		s := Text(val)
		raw[c.Name] = s
		hidden := secretWhere(c.Column, rows)
		// The raw value goes on to later steps, so it joins the mask and is
		// hidden wherever it is filled in. A number is hidden only where no
		// digit stands next to it, so it can't cut into longer numbers.
		if _, isBool := val.(bool); !isBool && (run.SecretName(c.Name) || hidden) {
			mask.AddNumber(s)
		}
		if c.Column == "" && c.Subject == "row" {
			addSecretCells(val, mask)
		}
		v, masked := mask.Value(c.Name, s)
		switch {
		case hidden:
			v, masked = run.Masked, true
		case c.Column == "" && c.Subject == "row" && !run.SecretName(c.Name):
			// A whole row: mask it as JSON, so it stays an object, and
			// hide the cells of its secret-named columns.
			v = string(hideSecretKeys(mask.JSON(s)))
			masked = v != s
		}
		out = append(out, run.Captured{Name: c.Name, Value: v, Masked: masked})
	}
	return out, raw, nil
}

// Text shows a value as one cell: strings as they are, NULL for null and
// JSON for the rest.
func Text(v any) string {
	switch x := v.(type) {
	case nil:
		return run.Null
	case string:
		return x
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// record keeps the rows in the run, capped and masked.
func record(q *run.Query, rows *Rows, mask *run.Masker) {
	q.Columns = rows.Columns
	q.RowCount = rows.Count()
	for i, r := range rows.Values {
		if i >= MaxRows {
			q.Truncated = true
			break
		}
		cells := make([]string, len(r))
		for k, v := range r {
			s := Text(v)
			if k < len(rows.Columns) && run.SecretName(rows.Columns[k]) && v != nil {
				s = run.Masked // a column named like a secret is hidden whole
			}
			if len([]rune(s)) > MaxCell {
				s = mask.Cut(string([]rune(s)[:MaxCell])) + "…"
				q.Truncated = true
			} else {
				s = mask.Text(s)
			}
			cells[k] = s
		}
		q.Rows = append(q.Rows, cells)
	}
}

// hideSecretColumns adds the values of every column named like a secret
// to the mask, so they are hidden wherever a check or capture shows them.
func hideSecretColumns(rows *Rows, mask *run.Masker) {
	for k, c := range rows.Columns {
		if !run.SecretName(c) {
			continue
		}
		for _, r := range rows.Values {
			// Text only: the rows hide these cells whole, and checks and
			// captures of the column are masked by name. A number joins
			// the mask only when a capture hands it to later steps.
			if k < len(r) {
				if v, ok := r[k].(string); ok {
					mask.AddNumber(v)
				}
			}
		}
	}
}

// addSecretCells adds the secret-named cells of a captured whole row to
// the mask, so later steps that use the row don't show them.
func addSecretCells(row any, mask *run.Masker) {
	obj, ok := row.(map[string]any)
	if !ok {
		return
	}
	for k, v := range obj {
		switch v.(type) {
		case nil, bool:
			continue
		}
		if run.SecretName(k) {
			mask.AddNumber(Text(v))
		}
	}
}

// hideSecretKeys masks the values of secret-named keys in a whole row.
func hideSecretKeys(raw json.RawMessage) json.RawMessage {
	var obj map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber() // keep bigints exact
	if dec.Decode(&obj) != nil {
		return raw
	}
	changed := false
	for k, v := range obj {
		if run.SecretName(k) && v != nil {
			obj[k], changed = run.Masked, true
		}
	}
	if !changed {
		return raw
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return b
}

// secretWhere says whether a check or capture reads a column named like
// a secret, or a whole row that holds one.
func secretWhere(column string, rows *Rows) bool {
	if column != "" {
		return run.SecretName(column)
	}
	return false
}

func indexOf(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

func columnList(cols []string) string {
	if len(cols) == 0 {
		return "no columns"
	}
	return strings.Join(cols, ", ")
}

// Where says in words what a row or column check looks at, such as
// "Row 0, column status" or "Column status".
func Where(subject string, row *int, column string) string {
	s := describeWhere(row, column)
	if s == "" {
		s = subject
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func rowIndex(row *int) int {
	if row == nil {
		return 0
	}
	return *row
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

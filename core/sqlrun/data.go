package sqlrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/JustinTurkaly/proofstack/internal/storeplugin"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// MaxRecords is how many records a data step reads before it refuses the
// read as too big: a scan or a topic with more needs a narrower read.
const MaxRecords = 1000

// MissingError says the store has no such key, set, namespace or topic.
type MissingError struct{ What string }

func (e *MissingError) Error() string { return e.What }

func missing(format string, a ...any) error { return &MissingError{What: fmt.Sprintf(format, a...)} }

// Record is one record a data step read, as JSON would hold it.
type Record = map[string]any

// DataReader reads a data step's records from the store at conn. Read is
// the default; tests swap in their own.
type DataReader func(ctx context.Context, conn string, d plan.Data) ([]Record, error)

// DataStep runs a data step: it reads the store the step names, keeps the
// records its where matches, and checks them as a sql step checks rows.
// It retries when the step says to, and records the read and the records
// in Run IR, size-capped and masked. The store's address is never kept.
func DataStep(ctx context.Context, st plan.Step, vars map[string]string, mask *run.Masker, read DataReader) (out run.Step, captured map[string]string) {
	if read == nil {
		read = Read
	}
	out = run.Step{ID: st.ID, Name: st.Name}
	start := time.Now()
	defer func() { out.DurationMs = time.Since(start).Milliseconds() }()
	if st.Data == nil {
		out.Status, out.Error = run.Errored, "a data step needs a data field"
		return out, nil
	}
	conn, err := Lookup(st.Data.Connection, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, err.Error()
		return out, nil
	}
	mask.Add(Secrets(conn)...)
	d, err := fillData(*st.Data, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(err.Error())
		return out, nil
	}
	keepTrying(ctx, st, &out, func() {
		out.Error, out.Expects, out.Captures, captured = "", nil, nil, nil
		qctx, cancel := context.WithTimeout(ctx, QueryTimeout)
		recs, err := read(qctx, conn, d)
		cancel()
		out.Query = &run.Query{Store: d.Store, Connection: d.Connection, Text: mask.Text(Describe(d))}
		var miss *MissingError
		switch {
		case errors.As(err, &miss):
			// A missing key, set or topic is the store's answer, not a
			// broken run: the step fails and says which.
			out.Status, out.Error = run.Failed, mask.Text(err.Error())
		case err != nil:
			out.Status, out.Error = run.Errored, mask.Text(err.Error())
		default:
			captured = judge(&out, st, recordRows(where(recs, d.Where)), mask)
		}
	})
	return out, captured
}

// fillData puts {{vars}} into the parts of a read that may use them.
func fillData(d plan.Data, vars map[string]string) (plan.Data, error) {
	var unset string
	fill := func(s string) string {
		return reVar.ReplaceAllStringFunc(s, func(m string) string {
			name := reVar.FindStringSubmatch(m)[1]
			v, ok := vars[name]
			if !ok && unset == "" {
				unset = name
			}
			return v
		})
	}
	d.Command = append([]string(nil), d.Command...)
	for i := range d.Command {
		d.Command[i] = fill(d.Command[i])
	}
	d.Key, d.Topic, d.Path = fill(d.Key), fill(d.Topic), fill(d.Path)
	d.Where = append([]plan.Pair(nil), d.Where...)
	for i := range d.Where {
		d.Where[i].Value = fill(d.Where[i].Value)
	}
	if unset != "" {
		return d, fmt.Errorf("the read uses {{%s}}, which no var or earlier capture set", unset)
	}
	return d, nil
}

// Describe says a read in the store's own words, as the run and the
// evidence page show it.
func Describe(d plan.Data) string {
	var s string
	switch d.Store {
	case plan.StoreRedis:
		s = strings.Join(d.Command, " ")
	case plan.StoreAerospike:
		if d.Key != "" {
			s = fmt.Sprintf("get %s.%s key %s", d.Namespace, d.Set, d.Key)
		} else {
			s = fmt.Sprintf("scan %s.%s", d.Namespace, d.Set)
		}
	case plan.StorePulsar:
		s = fmt.Sprintf("read persistent://%s from the earliest message", pulsarTopic(d.Topic))
	case plan.StoreWireMock:
		m, p := d.Method, d.Path
		if m == "" {
			m = "any method"
		}
		if p == "" {
			p = "any path"
		}
		s = fmt.Sprintf("requests WireMock received: %s %s", m, p)
	default:
		s = "read through " + storeplugin.Prefix + d.Store
		if d.Path != "" {
			s += " at " + d.Path
		}
		if d.Key != "" {
			s += " key " + d.Key
		}
	}
	if len(d.Where) > 0 {
		var w []string
		for _, p := range d.Where {
			w = append(w, p.Name+" = "+p.Value)
		}
		s += " where " + strings.Join(w, " and ")
	}
	return s
}

// where keeps the records whose fields equal the pairs' values.
func where(recs []Record, ps []plan.Pair) []Record {
	if len(ps) == 0 {
		return recs
	}
	var out []Record
	for _, r := range recs {
		ok := true
		for _, p := range ps {
			v, found := field(r, p.Name)
			if !found || Text(v) != p.Value {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

// field finds a dotted path in a record: body.campaign.id. A number picks
// from a list, counted from 0: payload.history.0.text.
func field(r Record, path string) (any, bool) {
	if v, ok := r[path]; ok {
		return v, true // a field whose own name holds a dot
	}
	var cur any = r
	for _, part := range strings.Split(path, ".") {
		if list, isList := cur.([]any); isList {
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(list) {
				return nil, false
			}
			cur = list[i]
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// recordRows lays records out as rows: one column for each field any
// record has, key first, then in the order the fields first appear.
func recordRows(recs []Record) *Rows {
	rows := &Rows{Values: [][]any{}}
	idx := map[string]int{}
	add := func(c string) {
		if _, ok := idx[c]; !ok {
			idx[c] = len(rows.Columns)
			rows.Columns = append(rows.Columns, c)
		}
	}
	norm := make([]Record, len(recs))
	for i, r := range recs {
		norm[i] = jsonReady(r)
		if _, ok := norm[i]["key"]; ok {
			add("key")
		}
	}
	for _, r := range norm {
		keys := make([]string, 0, len(r))
		for k := range r {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k)
		}
	}
	if len(rows.Columns) == 0 && len(recs) == 0 {
		rows.Columns = []string{"key"} // so row_count counts rows, not writes
	}
	for _, r := range norm {
		vals := make([]any, len(rows.Columns))
		for k, v := range r {
			vals[idx[k]] = v
		}
		rows.Values = append(rows.Values, vals)
	}
	return rows
}

// jsonReady turns a record into the shapes JSON gives back, with whole
// numbers kept exact, so checks see what they would in a JSON body.
func jsonReady(r Record) Record {
	b, err := json.Marshal(r)
	if err != nil {
		return r
	}
	var out Record
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if dec.Decode(&out) != nil {
		return r
	}
	return out
}

// decodeValue reads a stored string as JSON when it is a JSON object or
// list, and keeps it as a string otherwise.
func decodeValue(s string) any {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
		var v any
		dec := json.NewDecoder(strings.NewReader(t))
		dec.UseNumber()
		if dec.Decode(&v) == nil && !dec.More() {
			return v
		}
	}
	return s
}

// keyed makes a record of a stored value: an object's fields with the
// store's key beside them, or {key, value} for anything else.
func keyed(key any, v any) Record {
	if m, ok := v.(map[string]any); ok {
		r := Record{}
		for k, x := range m {
			r[k] = x
		}
		if _, taken := r["key"]; !taken {
			r["key"] = key
		}
		return r
	}
	return Record{"key": key, "value": v}
}

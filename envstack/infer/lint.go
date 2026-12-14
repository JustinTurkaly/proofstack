package infer

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// SchemaFunc gives a store's live schema; a *store.NotFoundError means the
// store is gone.
type SchemaFunc func(name string) (*store.Schema, error)

// LintResult is what lint looked at.
type LintResult struct {
	Problems []factory.Problem `json:"problems"`
	Checked  []string          `json:"checked"` // factories checked against a schema
	Skipped  []Skip            `json:"skipped"` // factories lint can't check, and why
}

// Lint checks every factory that writes to a Postgres table or a Pulsar
// topic with a registered schema against that schema: each field, ref and
// allowed value, and each required column the factory leaves out.
func Lint(lib factory.Library, schema SchemaFunc) (*LintResult, error) {
	res := &LintResult{Problems: []factory.Problem{}, Checked: []string{}, Skipped: []Skip{}}
	cache := map[string]*store.Schema{}
	gone := map[string]bool{}
	get := func(name string) (*store.Schema, error) {
		if sc, ok := cache[name]; ok || gone[name] {
			return sc, nil
		}
		sc, err := schema(name)
		var nf *store.NotFoundError
		if errors.As(err, &nf) {
			gone[name] = true
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		cache[name] = sc
		return sc, nil
	}
	add := func(f *factory.Factory, path, msg, fix string) {
		res.Problems = append(res.Problems, factory.Problem{File: f.File, Path: "$." + f.Name + path, Message: msg, Fix: fix})
	}
	for _, n := range lib.Names() {
		f := lib[n]
		if f.Via == "api" {
			res.Skipped = append(res.Skipped, Skip{Store: n, Why: "made through " + f.Store + "'s API, which checks its own input"})
			continue
		}
		sc, err := get(f.Store)
		if err != nil {
			return nil, err
		}
		if gone[f.Store] {
			add(f, ".store", "store "+f.Store+" doesn't exist any more",
				"point store: at its new name (envstack data stores lists them), or remove the factory")
			continue
		}
		if sc.Kind != "postgres" && !(sc.Kind == "pulsar" && registered(sc)) {
			res.Skipped = append(res.Skipped, Skip{Store: n, Why: sc.Kind + " store " + f.Store + " has no schema to check against"})
			continue
		}
		res.Checked = append(res.Checked, n)
		parent := lib[f.Extends]
		own := func(field string, v any) bool { // not just inherited
			if parent == nil || parent.Store != f.Store {
				return true
			}
			pv, ok := parent.Fields[field]
			return !ok || !reflect.DeepEqual(pv, v)
		}
		if sc.Kind == "pulsar" {
			lintTopic(f, sc, own, add)
		} else {
			lintTable(lib, f, sc, f.Fields, ".fields", own, get, add, true)
			for _, t := range sortedKeys(f.Traits) {
				lintTable(lib, f, sc, f.Traits[t].Fields, ".traits."+t, func(string, any) bool { return true }, get, add, false)
			}
		}
		for i, al := range f.Also {
			if parent != nil && i < len(parent.Also) {
				continue // the parent's own also, checked there
			}
			asc, err := get(al.Store)
			if err != nil {
				return nil, err
			}
			at := fmt.Sprintf(".also[%d]", i)
			if gone[al.Store] {
				add(f, at+".store", "store "+al.Store+" doesn't exist any more", "point store: at its new name (envstack data stores lists them)")
				continue
			}
			if asc.Kind == "postgres" {
				lintTable(lib, f, asc, al.Record, at+".record", func(string, any) bool { return true }, get, add, false)
			}
		}
	}
	return res, nil
}

func registered(sc *store.Schema) bool {
	return !(len(sc.Fields) == 1 && sc.Fields[0].Name == "value")
}

// lintTable checks fields against a table; whole says the fields are a
// whole record, so a required column left out is a problem.
func lintTable(lib factory.Library, f *factory.Factory, sc *store.Schema, fields map[string]any, at string,
	own func(string, any) bool, get func(string) (*store.Schema, error), add func(*factory.Factory, string, string, string), whole bool) {
	cols := map[string]*store.Field{}
	var names []string
	for _, c := range sc.Fields {
		cols[c.Name] = c
		names = append(names, c.Name)
	}
	var missing []string // required columns no field sets
	for _, c := range sc.Fields {
		if _, ok := fields[c.Name]; !ok && !c.Nullable && c.Default == "" {
			missing = append(missing, c.Name)
		}
	}
	for _, k := range sortedKeys(fields) {
		v := fields[k]
		if strings.HasPrefix(k, "_") || !own(k, v) {
			continue
		}
		c := cols[k]
		if c == nil {
			fix := "rename it to a column of " + sc.Store + " (" + strings.Join(names, ", ") + "), or start it with _ to keep it as a helper"
			if whole && len(missing) == 1 {
				fix = "it may be the column now called " + missing[0] + "; rename the field to " + missing[0]
			}
			add(f, at+"."+k, "field "+k+" isn't a column of "+sc.Store+" any more", fix)
			continue
		}
		if m, ok := v.(map[string]any); ok && len(m) >= 1 {
			if ref, ok := m["ref"].(string); ok {
				lintRef(lib, f, ref, m["field"], at+"."+k+".ref", get, add)
				continue
			}
		}
		allowed := c.Enum
		if allowed == nil && c.Check != "" && !isNumeric(strings.ToLower(c.Type)) {
			allowed = literals(c.Check)
		}
		if allowed == nil {
			continue
		}
		var vals []any
		if l, ok := oneOf(v); ok {
			vals = l
		} else if s, ok := v.(string); ok && !strings.Contains(s, "${") {
			vals = []any{s}
		}
		for _, x := range vals {
			s, ok := x.(string)
			if ok && !contains(allowed, s) {
				add(f, at+"."+k, fmt.Sprintf("%q isn't allowed in %s.%s, which takes %s", s, sc.Store, k, strings.Join(allowed, ", ")),
					"use one of "+strings.Join(allowed, ", "))
			}
		}
	}
	if whole {
		for _, m := range missing {
			add(f, at, "column "+m+" of "+sc.Store+" needs a value and the factory sets none",
				"add "+m+" to fields, or run envstack data infer --force on a scratch copy to see a draft")
		}
	}
}

// lintRef checks that a ref's field is a column of the parent's table.
func lintRef(lib factory.Library, f *factory.Factory, ref string, field any, at string, get func(string) (*store.Schema, error), add func(*factory.Factory, string, string, string)) {
	name, _, _ := strings.Cut(ref, ":")
	p := lib[name]
	if p == nil || p.Via == "api" {
		return
	}
	want, _ := field.(string)
	if want == "" {
		want = p.Key
	}
	if want == "" {
		want = "id"
	}
	psc, err := get(p.Store)
	if err != nil || psc == nil || psc.Kind != "postgres" {
		return
	}
	for _, c := range psc.Fields {
		if c.Name == want {
			return
		}
	}
	add(f, at, "the ref takes "+want+" from "+name+", but "+p.Store+" has no column "+want,
		"set field: on the ref, or key: on factory "+name+", to the column it should use")
}

// lintTopic checks a message's value against the topic's registered schema.
func lintTopic(f *factory.Factory, sc *store.Schema, own func(string, any) bool, add func(*factory.Factory, string, string, string)) {
	val, ok := f.Fields["value"].(map[string]any)
	if !ok || !own("value", f.Fields["value"]) {
		return
	}
	known := map[string]bool{}
	var names []string
	for _, c := range sc.Fields {
		known[c.Name] = true
		names = append(names, c.Name)
	}
	sort.Strings(names)
	for _, k := range sortedKeys(val) {
		if !known[k] {
			add(f, ".fields.value."+k, "field "+k+" isn't in "+sc.Store+"'s registered schema any more",
				"rename it to one of "+strings.Join(names, ", "))
		}
	}
	for _, c := range sc.Fields {
		if _, ok := val[c.Name]; !ok && !c.Nullable {
			add(f, ".fields.value", "the schema of "+sc.Store+" needs "+c.Name+" and the factory sets none", "add "+c.Name+" to value")
		}
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

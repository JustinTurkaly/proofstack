// Package factory makes seed records from YAML factories: defaults for
// every field, traits that change some of them, references to other
// factories, records written beside the main one, and records made through
// a service's own API. Every value comes from one random source, so the
// same seed makes the same records.
package factory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	envschema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

// Dir is where a repo keeps its factories, next to the stack file.
const Dir = "envstack/factories"

// Factory makes one kind of record.
type Factory struct {
	Name        string            `json:"-"`
	File        string            `json:"-"`
	Description string            `json:"description,omitempty"`
	Store       string            `json:"store,omitempty"`
	Extends     string            `json:"extends,omitempty"`
	Key         string            `json:"key,omitempty"`
	Fields      map[string]any    `json:"fields,omitempty"`
	Traits      map[string]*Trait `json:"traits,omitempty"`
	Also        []*Also           `json:"also,omitempty"`
	Via         string            `json:"via,omitempty"`
	Request     *Request          `json:"request,omitempty"`
	Capture     map[string]string `json:"capture,omitempty"`
}

// Trait changes some fields and may add records.
type Trait struct {
	Fields map[string]any
	Also   []*Also
}

// UnmarshalJSON reads a trait: every key but also is a field.
func (t *Trait) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	t.Fields = map[string]any{}
	for k, raw := range m {
		if k == "also" {
			if err := decode(raw, &t.Also); err != nil {
				return err
			}
			continue
		}
		var v any
		if err := decode(raw, &v); err != nil {
			return err
		}
		t.Fields[k] = v
	}
	return nil
}

// Also is a record written after the main one.
type Also struct {
	Store  string         `json:"store"`
	Each   any            `json:"each,omitempty"`
	Record map[string]any `json:"record"`
}

// Request is how a via: api factory asks the service for the record.
type Request struct {
	Method  string         `json:"method,omitempty"`
	Path    string         `json:"path"`
	Body    any            `json:"body,omitempty"`
	Headers map[string]any `json:"headers,omitempty"`
}

// Library is every factory a repo has, by name.
type Library map[string]*Factory

// Problem is one thing wrong with a factories file.
type Problem struct {
	File    string `json:"file"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

func (p Problem) String() string {
	s := p.File
	if p.Path != "" {
		s += " " + p.Path
	}
	s += ": " + p.Message
	if p.Fix != "" {
		s += " (fix: " + p.Fix + ")"
	}
	return s
}

// Error lists every problem the factories have.
type Error struct {
	Problems []Problem
	What     string // what has the problems; default "factories"
}

func (e *Error) Error() string {
	what := e.What
	if what == "" {
		what = "factories"
	}
	if len(e.Problems) == 1 {
		return "the " + what + " have a problem: " + e.Problems[0].String()
	}
	return fmt.Sprintf("the %s have %d problems; the first: %s", what, len(e.Problems), e.Problems[0])
}

// Load reads every *.yaml and *.yml under dir/envstack/factories, checks
// each file against the factory schema, and resolves extends.
func Load(dir string) (Library, error) {
	var files []string
	for _, pat := range []string{"*.yaml", "*.yml"} {
		m, _ := filepath.Glob(filepath.Join(dir, Dir, pat))
		files = append(files, m...)
	}
	sort.Strings(files)
	lib := Library{}
	var ps []Problem
	for _, path := range files {
		rel := filepath.ToSlash(filepath.Join(Dir, filepath.Base(path)))
		got, fps := loadFile(path, rel)
		ps = append(ps, fps...)
		for name, f := range got {
			if prev, ok := lib[name]; ok {
				ps = append(ps, Problem{File: rel, Path: "$." + name, Message: "factory " + name + " is also in " + prev.File,
					Fix: "give one of them another name"})
				continue
			}
			lib[name] = f
		}
	}
	if len(ps) == 0 {
		ps = lib.resolve()
	}
	if len(ps) == 0 {
		ps = lib.check()
	}
	if len(ps) > 0 {
		return nil, &Error{Problems: ps}
	}
	return lib, nil
}

func loadFile(path, rel string) (map[string]*Factory, []Problem) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, []Problem{{File: rel, Message: err.Error()}}
	}
	var v any
	if err := yaml.Unmarshal(b, &v); err != nil {
		return nil, []Problem{{File: rel, Message: "isn't valid YAML: " + err.Error(), Fix: "fix the YAML; envstack schema factory shows the shape"}}
	}
	if v == nil {
		return nil, nil
	}
	doc, err := json.Marshal(v)
	if err != nil {
		return nil, []Problem{{File: rel, Message: "can't be read as JSON: " + err.Error(),
			Fix: "use plain YAML values: strings, numbers, lists and maps with string keys"}}
	}
	errs, err := envschema.ValidateAs(envschema.Factory, doc)
	if err != nil {
		return nil, []Problem{{File: rel, Message: err.Error()}}
	}
	if len(errs) > 0 {
		var ps []Problem
		for _, e := range errs {
			ps = append(ps, Problem{File: rel, Path: e.Path, Message: e.Message, Fix: e.Fix})
		}
		return nil, ps
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(doc, &raw); err != nil {
		return nil, []Problem{{File: rel, Message: err.Error()}}
	}
	out := map[string]*Factory{}
	var ps []Problem
	for name, r := range raw {
		f := &Factory{}
		if err := decode(r, f); err != nil {
			ps = append(ps, Problem{File: rel, Path: "$." + name, Message: err.Error(), Fix: "compare it with envstack schema factory"})
			continue
		}
		f.Name, f.File = name, rel
		out[name] = f
	}
	return out, ps
}

// decode reads JSON keeping numbers exact.
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

// resolve folds every extends into the factory that names it: the
// parent's fields, traits and also records come first.
func (lib Library) resolve() []Problem {
	var ps []Problem
	done := map[string]bool{}
	var visit func(name string, seen []string) bool
	visit = func(name string, seen []string) bool {
		f := lib[name]
		if done[name] || f.Extends == "" {
			done[name] = true
			return true
		}
		for _, s := range seen {
			if s == name {
				ps = append(ps, Problem{File: f.File, Path: "$." + name + ".extends", Message: "extends forms a cycle: " + strings.Join(append(seen, name), " → "),
					Fix: "take extends out of one of them"})
				return false
			}
		}
		if _, ok := lib[f.Extends]; !ok {
			ps = append(ps, Problem{File: f.File, Path: "$." + name + ".extends", Message: "there is no factory " + f.Extends,
				Fix: "name one of: " + strings.Join(lib.Names(), ", ")})
			return false
		}
		if !visit(f.Extends, append(seen, name)) {
			return false
		}
		p := lib[f.Extends] // now merged with its own parents
		merged := &Factory{Name: f.Name, File: f.File, Extends: f.Extends, Description: f.Description, Store: p.Store, Key: p.Key,
			Fields: map[string]any{}, Traits: map[string]*Trait{}, Via: p.Via, Request: p.Request, Capture: p.Capture}
		for k, v := range p.Fields {
			merged.Fields[k] = v
		}
		for k, v := range f.Fields {
			merged.Fields[k] = v
		}
		for k, v := range p.Traits {
			merged.Traits[k] = v
		}
		for k, v := range f.Traits {
			merged.Traits[k] = v
		}
		merged.Also = append(append([]*Also{}, p.Also...), f.Also...)
		if f.Store != "" {
			merged.Store = f.Store
		}
		if f.Key != "" {
			merged.Key = f.Key
		}
		if f.Via != "" {
			merged.Via = f.Via
		}
		if f.Request != nil {
			merged.Request = f.Request
		}
		if f.Capture != nil {
			merged.Capture = f.Capture
		}
		lib[name] = merged
		done[name] = true
		return true
	}
	for _, n := range lib.Names() {
		visit(n, nil)
	}
	return ps
}

// check finds what the schema can't: a factory with no store, a via: api
// with no request, an unknown generator or fake kind, a ref to nothing.
func (lib Library) check() []Problem {
	var ps []Problem
	for _, n := range lib.Names() {
		f := lib[n]
		at := func(path string) string { return "$." + n + path }
		if f.Store == "" {
			ps = append(ps, Problem{File: f.File, Path: at(""), Message: "factory " + n + " has no store",
				Fix: "add store:, as envstack data stores names it, like db.app.users"})
		}
		if f.Via == "api" && f.Request == nil {
			ps = append(ps, Problem{File: f.File, Path: at(".request"), Message: "via: api needs a request",
				Fix: `add request: {method: POST, path: /v1/things, body: "${fields}"}`})
		}
		if f.Via == "" && (f.Request != nil || f.Capture != nil) {
			ps = append(ps, Problem{File: f.File, Path: at(".request"), Message: "request and capture only mean something with via: api",
				Fix: "add via: api, or take them out"})
		}
		for _, k := range sortedKeys(f.Fields) {
			ps = append(ps, lib.checkValue(f, at(".fields."+k), f.Fields[k])...)
		}
		for _, tn := range sortedKeys(f.Traits) {
			t := f.Traits[tn]
			for _, k := range sortedKeys(t.Fields) {
				ps = append(ps, lib.checkValue(f, at(".traits."+tn+"."+k), t.Fields[k])...)
			}
			for i, a := range t.Also {
				ps = append(ps, lib.checkAlso(f, at(fmt.Sprintf(".traits.%s.also[%d]", tn, i)), a)...)
			}
		}
		for i, a := range f.Also {
			ps = append(ps, lib.checkAlso(f, at(fmt.Sprintf(".also[%d]", i)), a)...)
		}
	}
	return ps
}

func (lib Library) checkAlso(f *Factory, path string, a *Also) []Problem {
	var ps []Problem
	for _, k := range sortedKeys(a.Record) {
		ps = append(ps, lib.checkValue(f, path+".record."+k, a.Record[k])...)
	}
	return ps
}

func (lib Library) checkValue(f *Factory, path string, v any) []Problem {
	switch x := v.(type) {
	case []any:
		var ps []Problem
		for i, e := range x {
			ps = append(ps, lib.checkValue(f, fmt.Sprintf("%s[%d]", path, i), e)...)
		}
		return ps
	case map[string]any:
		g, err := parseGen(x)
		if err != nil {
			return []Problem{{File: f.File, Path: path, Message: err.Error(), Fix: genFix}}
		}
		if g == nil {
			var ps []Problem
			for _, k := range sortedKeys(x) {
				ps = append(ps, lib.checkValue(f, path+"."+k, x[k])...)
			}
			return ps
		}
		if g.kind == "ref" {
			t, ok := lib[g.ref]
			if !ok {
				return []Problem{{File: f.File, Path: path, Message: "ref names no factory " + g.ref, Fix: "name one of: " + strings.Join(lib.Names(), ", ")}}
			}
			for _, tr := range g.traits {
				if _, ok := t.Traits[tr]; !ok {
					return []Problem{{File: f.File, Path: path, Message: "factory " + g.ref + " has no trait " + tr, Fix: traitFix(t)}}
				}
			}
		}
	}
	return nil
}

func traitFix(f *Factory) string {
	if len(f.Traits) == 0 {
		return "factory " + f.Name + " has no traits"
	}
	return "use one of: " + strings.Join(sortedKeys(f.Traits), ", ")
}

// Names lists the factories, sorted.
func (lib Library) Names() []string { return sortedKeys(lib) }

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

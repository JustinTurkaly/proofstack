// Package dataset reads datasets, named scenes made from factories, and
// loads them into an instance's stores.
//
// A dataset lists records to make, in order, each kept by its name so a
// later record or an output can use ${NAME.FIELD}. It can include other
// datasets, which load first.
package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/store"
	envschema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

// Dir is where datasets live, beside the stack file.
const Dir = "envstack/datasets"

// Entry is one named record, or count of them, to make.
type Entry struct {
	Name    string         `json:"name"`
	Factory string         `json:"factory"`
	Traits  []string       `json:"traits,omitempty"`
	Set     map[string]any `json:"set,omitempty"`
	Count   int            `json:"count,omitempty"` // 0: one record, kept as Name; N: Name_1 to Name_N
}

// Dataset is one scene.
type Dataset struct {
	Name        string            `json:"name"`
	File        string            `json:"file"`
	Description string            `json:"description,omitempty"`
	Include     []string          `json:"include,omitempty"`
	Make        []Entry           `json:"make"`
	Outputs     map[string]string `json:"outputs,omitempty"`
}

// Library is every dataset, by name.
type Library map[string]*Dataset

// Names lists the datasets, sorted.
func (lib Library) Names() []string {
	out := make([]string, 0, len(lib))
	for k := range lib {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type problem = factory.Problem

// Load reads every dataset file under dir and checks it against the
// factories it uses.
func Load(dir string, factories factory.Library) (Library, error) {
	var files []string
	for _, pat := range []string{"*.yaml", "*.yml"} {
		m, _ := filepath.Glob(filepath.Join(dir, Dir, pat))
		files = append(files, m...)
	}
	sort.Strings(files)
	lib := Library{}
	var ps []problem
	for _, path := range files {
		rel := filepath.ToSlash(filepath.Join(Dir, filepath.Base(path)))
		got, fps := loadFile(path, rel, factories)
		ps = append(ps, fps...)
		for _, d := range got {
			if prev, ok := lib[d.Name]; ok {
				ps = append(ps, problem{File: rel, Path: "$." + d.Name, Message: "dataset " + d.Name + " is also in " + prev.File,
					Fix: "give one of them another name"})
				continue
			}
			lib[d.Name] = d
		}
	}
	for _, name := range lib.Names() {
		d := lib[name]
		for i, inc := range d.Include {
			if _, ok := lib[inc]; !ok {
				ps = append(ps, problem{File: d.File, Path: fmt.Sprintf("$.%s.include[%d]", name, i), Message: "there is no dataset " + inc,
					Fix: "name one of: " + strings.Join(lib.Names(), ", ")})
			}
		}
	}
	if len(ps) == 0 {
		for _, name := range lib.Names() {
			if _, err := lib.Plan(name); err != nil {
				d := lib[name]
				ps = append(ps, problem{File: d.File, Path: "$." + name, Message: err.Error(), Fix: planFix(err)})
			}
		}
	}
	if len(ps) > 0 {
		return nil, &factory.Error{Problems: ps, What: "datasets"}
	}
	return lib, nil
}

func loadFile(path, rel string, factories factory.Library) ([]*Dataset, []problem) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, []problem{{File: rel, Message: err.Error()}}
	}
	var node yaml.Node
	if err := yaml.Unmarshal(b, &node); err != nil {
		return nil, []problem{{File: rel, Message: "isn't valid YAML: " + err.Error(), Fix: "fix the YAML; envstack schema dataset shows the shape"}}
	}
	if len(node.Content) == 0 {
		return nil, nil
	}
	var v any
	if err := node.Decode(&v); err != nil {
		return nil, []problem{{File: rel, Message: err.Error()}}
	}
	doc, err := json.Marshal(v)
	if err != nil {
		return nil, []problem{{File: rel, Message: "can't be read as JSON: " + err.Error(),
			Fix: "use plain YAML values: strings, numbers, lists and maps with string keys"}}
	}
	errs, err := envschema.ValidateAs(envschema.Dataset, doc)
	if err != nil {
		return nil, []problem{{File: rel, Message: err.Error()}}
	}
	if len(errs) > 0 {
		var ps []problem
		for _, e := range errs {
			ps = append(ps, problem{File: rel, Path: e.Path, Message: e.Message, Fix: e.Fix})
		}
		return nil, ps
	}
	var raw map[string]struct {
		Description string                     `json:"description"`
		Include     []string                   `json:"include"`
		Make        map[string]json.RawMessage `json:"make"`
		Outputs     map[string]string          `json:"outputs"`
	}
	if err := decode(doc, &raw); err != nil {
		return nil, []problem{{File: rel, Message: err.Error()}}
	}
	var out []*Dataset
	var ps []problem
	for _, name := range keysInOrder(node.Content[0]) {
		r := raw[name]
		d := &Dataset{Name: name, File: rel, Description: r.Description, Include: r.Include, Outputs: r.Outputs}
		for _, rec := range makeOrder(node.Content[0], name) {
			e, err := entry(rec, r.Make[rec], factories)
			if err != nil {
				ps = append(ps, problem{File: rel, Path: "$." + name + ".make." + rec, Message: err.Error(),
					Fix: "write FACTORY, FACTORY:TRAIT,TRAIT or {FACTORY: [TRAIT], FIELD: VALUE, count: N}; envstack data factories lists the factories"})
				continue
			}
			d.Make = append(d.Make, e)
		}
		out = append(out, d)
	}
	return out, ps
}

// entry reads one record of make: a factory name, or a map with the
// factory as one key.
func entry(name string, raw json.RawMessage, factories factory.Library) (Entry, error) {
	e := Entry{Name: name}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		f, traits, _ := strings.Cut(s, ":")
		e.Factory = f
		if traits != "" {
			e.Traits = strings.Split(traits, ",")
		}
		return e, checkFactory(e, factories)
	}
	var m map[string]any
	if err := decode(raw, &m); err != nil {
		return e, err
	}
	for _, k := range sortedKeys(m) {
		if k == "count" {
			n, err := m[k].(json.Number).Int64()
			if err != nil || n < 1 {
				return e, fmt.Errorf("count is %v; use a whole number from 1 to 10000", m[k])
			}
			e.Count = int(n)
			continue
		}
		if _, ok := factories[k]; ok {
			if e.Factory != "" {
				return e, fmt.Errorf("names two factories, %s and %s; a record comes from one", e.Factory, k)
			}
			e.Factory = k
			switch t := m[k].(type) {
			case nil:
			case []any:
				for _, x := range t {
					s, ok := x.(string)
					if !ok {
						return e, fmt.Errorf("%s: traits are names, and %v isn't one", k, x)
					}
					e.Traits = append(e.Traits, s)
				}
			case string:
				e.Traits = strings.Split(t, ",")
			default:
				return e, fmt.Errorf("%s: give its traits as a list, like {%s: [trait]}, or nothing", k, k)
			}
			continue
		}
		if e.Set == nil {
			e.Set = map[string]any{}
		}
		e.Set[k] = m[k]
	}
	if e.Factory == "" {
		return e, fmt.Errorf("names no factory: none of %s is one", strings.Join(sortedKeys(m), ", "))
	}
	return e, checkFactory(e, factories)
}

func checkFactory(e Entry, factories factory.Library) error {
	f, ok := factories[e.Factory]
	if !ok {
		return fmt.Errorf("there is no factory %s", e.Factory)
	}
	for _, t := range e.Traits {
		if _, ok := f.Traits[t]; !ok {
			return fmt.Errorf("factory %s has no trait %s", e.Factory, t)
		}
	}
	return nil
}

// PlanError is a problem with how datasets include each other.
type PlanError struct {
	Cycle []string
	Twice []string // a record name and the two datasets that make it
}

func (e *PlanError) Error() string {
	if e.Cycle != nil {
		return "include forms a cycle: " + strings.Join(e.Cycle, " → ")
	}
	return fmt.Sprintf("record %s is made by both %s and %s", e.Twice[0], e.Twice[1], e.Twice[2])
}

func planFix(err error) string {
	if pe, ok := err.(*PlanError); ok && pe.Cycle == nil {
		return "rename the record in one of them"
	}
	return "take one include out"
}

// Plan lists the datasets to load for name, each once, included ones
// first. It refuses a cycle, and two datasets that make a record of the
// same name.
func (lib Library) Plan(name string) ([]*Dataset, error) {
	var out []*Dataset
	done := map[string]bool{}
	var visit func(n string, path []string) error
	visit = func(n string, path []string) error {
		for _, p := range path {
			if p == n {
				return &PlanError{Cycle: append(append([]string{}, path...), n)}
			}
		}
		if done[n] {
			return nil
		}
		d, ok := lib[n]
		if !ok {
			return fmt.Errorf("there is no dataset %s", n)
		}
		for _, inc := range d.Include {
			if err := visit(inc, append(path, n)); err != nil {
				return err
			}
		}
		done[n] = true
		out = append(out, d)
		return nil
	}
	if err := visit(name, nil); err != nil {
		return nil, err
	}
	by := map[string]string{}
	for _, d := range out {
		for _, e := range d.Make {
			for _, n := range e.names() {
				if prev, ok := by[n]; ok {
					return nil, &PlanError{Twice: []string{n, prev, d.Name}}
				}
				by[n] = d.Name
			}
		}
	}
	return out, nil
}

// names are the names an entry's records are kept by.
func (e Entry) names() []string {
	if e.Count == 0 {
		return []string{e.Name}
	}
	out := make([]string, e.Count)
	for i := range out {
		out[i] = fmt.Sprintf("%s_%d", e.Name, i+1)
	}
	return out
}

// Result is what a load made.
type Result struct {
	Datasets []string                `json:"datasets"`
	Records  map[string]store.Record `json:"records"`
	Outputs  map[string]string       `json:"outputs"`
}

// Run makes every record of the planned datasets, in order, then works
// out the outputs of each.
func Run(ctx context.Context, m *factory.Maker, plan []*Dataset) (*Result, error) {
	res := &Result{Records: map[string]store.Record{}, Outputs: map[string]string{}}
	for _, d := range plan {
		res.Datasets = append(res.Datasets, d.Name)
		for _, e := range d.Make {
			for _, n := range e.names() {
				rec, err := m.Make(ctx, e.Factory, e.Traits, e.Set)
				if err != nil {
					return res, &RecordError{Dataset: d.Name, Record: n, Err: err}
				}
				m.State.Named[n] = rec
				res.Records[n] = rec
			}
		}
	}
	for _, d := range plan {
		for _, k := range sortedKeys(d.Outputs) {
			v, err := m.Expand(ctx, d.Outputs[k])
			if err != nil {
				return res, &RecordError{Dataset: d.Name, Output: k, Err: err}
			}
			switch x := v.(type) {
			case string:
				res.Outputs[k] = x
			default:
				b, _ := json.Marshal(x)
				res.Outputs[k] = strings.Trim(string(b), `"`)
			}
		}
	}
	return res, nil
}

// RecordError names the dataset and record, or output, a failure came from.
type RecordError struct {
	Dataset, Record, Output string
	Err                     error
}

func (e *RecordError) Error() string {
	if e.Output != "" {
		return fmt.Sprintf("dataset %s, output %s: %v", e.Dataset, e.Output, e.Err)
	}
	return fmt.Sprintf("dataset %s, record %s: %v", e.Dataset, e.Record, e.Err)
}

func (e *RecordError) Unwrap() error { return e.Err }

func keysInOrder(n *yaml.Node) []string {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	var out []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, n.Content[i].Value)
	}
	return out
}

// makeOrder is the order of a dataset's make keys, as written.
func makeOrder(root *yaml.Node, dataset string) []string {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != dataset {
			continue
		}
		d := root.Content[i+1]
		for j := 0; j+1 < len(d.Content); j += 2 {
			if d.Content[j].Value == "make" {
				return keysInOrder(d.Content[j+1])
			}
		}
	}
	return nil
}

func decode(b []byte, v any) error {
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	return d.Decode(v)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Package schema holds the JSON Schemas for the three Proofstack models and
// a small validator for them. The validator supports the subset of JSON
// Schema 2020-12 the schemas use, so Proofstack needs no outside library,
// and every error comes back with its JSON path and a fix hint.
package schema

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed *.v1.json
var files embed.FS

// Names maps each schema id to its file.
var Names = map[string]string{
	"proofstack.spec/v1":   "spec.v1.json",
	"proofstack.plan/v1":   "plan.v1.json",
	"proofstack.run/v1":    "run.v1.json",
	"proofstack.replay/v1": "replay.v1.json",
}

// Error is one problem in a document.
type Error struct {
	Path    string `json:"path"`    // JSON path, like $.scenarios[0].steps[1].kind
	Message string `json:"message"` // what is wrong
	Fix     string `json:"fix"`     // how to fix it
}

func (e Error) String() string { return fmt.Sprintf("%s: %s (fix: %s)", e.Path, e.Message, e.Fix) }

// Raw returns a schema file by id, such as "proofstack.plan/v1".
func Raw(id string) ([]byte, error) {
	f, ok := Names[id]
	if !ok {
		return nil, fmt.Errorf("unknown schema %q", id)
	}
	return files.ReadFile(f)
}

// Validate checks a document against the schema its "schema" field names.
// It returns every problem found; an error means the input isn't JSON.
func Validate(doc []byte) ([]Error, error) {
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(doc, &head); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	if _, ok := Names[head.Schema]; !ok {
		return []Error{{Path: "$.schema", Message: fmt.Sprintf("unknown schema %q", head.Schema),
			Fix: "set schema to one of: " + strings.Join(ids(), ", ")}}, nil
	}
	return ValidateAs(head.Schema, doc)
}

// ValidateAs checks a document against the named schema.
func ValidateAs(id string, doc []byte) ([]Error, error) {
	s, err := load(id)
	if err != nil {
		return nil, err
	}
	return s.validate(doc)
}

func (s *compiled) validate(doc []byte) ([]Error, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	var errs []Error
	s.check(s.root, v, "$", &errs)
	return errs, nil
}

func ids() []string {
	out := make([]string, 0, len(Names))
	for k := range Names {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type node = map[string]any

type compiled struct {
	root node
	defs map[string]node
}

// ValidateWith checks a document against a schema given as JSON, for
// schemas that live outside this package. It supports the same subset of
// JSON Schema as ValidateAs.
func ValidateWith(schemaJSON, doc []byte) ([]Error, error) {
	s, err := compile("schema", schemaJSON)
	if err != nil {
		return nil, err
	}
	return s.validate(doc)
}

func load(id string) (*compiled, error) {
	b, err := Raw(id)
	if err != nil {
		return nil, err
	}
	return compile(id, b)
}

func compile(name string, b []byte) (*compiled, error) {
	var root node
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("schema %s is not valid JSON: %w", name, err)
	}
	c := &compiled{root: root, defs: map[string]node{}}
	if d, ok := root["$defs"].(node); ok {
		for k, v := range d {
			if n, ok := v.(node); ok {
				c.defs[k] = n
			}
		}
	}
	return c, nil
}

func (c *compiled) check(s node, v any, path string, errs *[]Error) {
	if ref, ok := s["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/$defs/")
		if d, ok := c.defs[name]; ok {
			c.check(d, v, path, errs)
		}
		return
	}
	add := func(msg, fix string) { *errs = append(*errs, Error{Path: path, Message: msg, Fix: fix}) }

	if want, ok := s["type"].(string); ok && !isType(v, want) {
		add(fmt.Sprintf("is %s, want %s", typeOf(v), article(want)), "use "+article(want))
		return
	}
	if want, ok := s["const"]; ok && !equal(v, want) {
		add(fmt.Sprintf("is %s, want %s", show(v), show(want)), fmt.Sprintf("set it to %s", show(want)))
	}
	if list, ok := s["enum"].([]any); ok && !inList(v, list) {
		fix := "use one of: " + joinShown(list)
		if str, ok := v.(string); ok {
			if near := closest(str, list); near != "" {
				fix = fmt.Sprintf("did you mean %q? Allowed: %s", near, joinShown(list))
			}
		}
		add(fmt.Sprintf("%s is not allowed", show(v)), fix)
	}

	switch x := v.(type) {
	case string:
		if n, ok := num(s["minLength"]); ok && float64(len([]rune(x))) < n {
			add("is empty", "write something here")
		}
		if p, ok := s["pattern"].(string); ok {
			if re, err := regexp.Compile(p); err == nil && !re.MatchString(x) {
				fix, _ := s["x-fix"].(string)
				if fix == "" {
					fix = "match the pattern " + p
				}
				add(fmt.Sprintf("%q is not in the right form", x), fix)
			}
		}
		if s["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339, x); err != nil {
				add(fmt.Sprintf("%q is not a date-time", x), `use RFC 3339, like "2026-12-13T19:40:00Z"`)
			}
		}
	case json.Number:
		if n, ok := num(s["minimum"]); ok {
			if f, err := x.Float64(); err == nil && f < n {
				add(fmt.Sprintf("%s is below the minimum of %v", x, n), fmt.Sprintf("use %v or more", n))
			}
		}
	case []any:
		if n, ok := num(s["minItems"]); ok && float64(len(x)) < n {
			add(fmt.Sprintf("has %d items, want at least %v", len(x), n), fmt.Sprintf("add at least %v", n))
		}
		if items, ok := s["items"].(node); ok {
			for i, it := range x {
				c.check(items, it, fmt.Sprintf("%s[%d]", path, i), errs)
			}
		}
	case map[string]any:
		props, _ := s["properties"].(node)
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				name, _ := r.(string)
				if _, has := x[name]; !has {
					*errs = append(*errs, Error{Path: path + "." + name, Message: "is missing", Fix: fmt.Sprintf("add %q", name)})
				}
			}
		}
		names, _ := s["propertyNames"].(node)
		for _, k := range sortedKeys(x) {
			if names != nil {
				c.checkName(names, k, path, errs)
			}
			ps, known := props[k].(node)
			if !known {
				if extra, ok := s["additionalProperties"].(node); ok {
					c.check(extra, x[k], path+"."+k, errs)
					continue
				}
				if s["additionalProperties"] == false {
					fix := fmt.Sprintf("remove %q", k)
					if near := closest(k, keysAsAny(props)); near != "" {
						fix = fmt.Sprintf("did you mean %q? Otherwise remove it", near)
					}
					*errs = append(*errs, Error{Path: path + "." + k, Message: "is not a known field", Fix: fix})
				}
				continue
			}
			c.check(ps, x[k], path+"."+k, errs)
		}
	}

	if all, ok := s["allOf"].([]any); ok {
		for _, a := range all {
			if n, ok := a.(node); ok {
				c.check(n, v, path, errs)
			}
		}
	}
	if any, ok := s["anyOf"].([]any); ok && !c.anyMatch(any, v, path) {
		msg, _ := s["x-anyof-message"].(string)
		if msg == "" {
			msg = "doesn't match any allowed shape"
		}
		fix, _ := s["x-anyof-fix"].(string)
		if fix == "" {
			fix = "compare it with the schema"
		}
		add(msg, fix)
	}
	if cond, ok := s["if"].(node); ok && c.matches(cond, v, path) {
		if then, ok := s["then"].(node); ok {
			c.check(then, v, path, errs)
		}
	}
}

// checkName checks one key of an object against propertyNames. Its
// errors point at the key itself.
func (c *compiled) checkName(s node, k, path string, errs *[]Error) {
	var errsK []Error
	c.check(s, k, path+"."+k, &errsK)
	for _, e := range errsK {
		e.Message = "name " + e.Message
		*errs = append(*errs, e)
	}
}

func (c *compiled) matches(s node, v any, path string) bool {
	var errs []Error
	c.check(s, v, path, &errs)
	return len(errs) == 0
}

func (c *compiled) anyMatch(list []any, v any, path string) bool {
	for _, a := range list {
		if n, ok := a.(node); ok && c.matches(n, v, path) {
			return true
		}
	}
	return false
}

func isType(v any, want string) bool {
	switch want {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	case "null":
		return v == nil
	}
	return true
}

func typeOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "an object"
	case []any:
		return "an array"
	case string:
		return "a string"
	case bool:
		return "a boolean"
	case json.Number:
		if _, err := x.Int64(); err == nil {
			return "an integer"
		}
		return "a number"
	}
	return "unknown"
}

func article(t string) string {
	switch t {
	case "object", "array", "integer":
		return "an " + t
	}
	return "a " + t
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func equal(a, b any) bool {
	if n, ok := a.(json.Number); ok {
		f, err := n.Float64()
		bf, ok2 := b.(float64)
		return err == nil && ok2 && f == bf
	}
	return show(a) == show(b)
}

func inList(v any, list []any) bool {
	for _, x := range list {
		if equal(v, x) {
			return true
		}
	}
	return false
}

func show(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func joinShown(list []any) string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = show(x)
	}
	return strings.Join(out, ", ")
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keysAsAny(m node) []any {
	out := make([]any, 0, len(m))
	for _, k := range sortedKeys(m) {
		out = append(out, k)
	}
	return out
}

// closest returns the allowed string nearest to s, if it's a likely typo.
func closest(s string, list []any) string {
	best, bestD := "", 1<<30
	for _, x := range list {
		cand, ok := x.(string)
		if !ok {
			continue
		}
		if d := distance(strings.ToLower(s), strings.ToLower(cand)); d < bestD {
			best, bestD = cand, d
		}
	}
	if bestD <= 2 || (bestD <= 3 && len(s) > 6) {
		return best
	}
	return ""
}

// distance is the Levenshtein edit distance.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

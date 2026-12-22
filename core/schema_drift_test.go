package core

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/mutate"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/core/usage"
	"github.com/JustinTurkaly/proofstack/schema"
)

// Each Go type and the schema object it must match. "" is the schema root.
var shapes = []struct {
	schema string
	def    string
	typ    any
}{
	{spec.Schema, "", spec.Doc{}},
	{spec.Schema, "source", spec.Source{}},
	{spec.Schema, "requirement", spec.Requirement{}},
	{spec.Schema, "parts", spec.Parts{}},
	{spec.Schema, "scenario", spec.Scenario{}},
	{spec.Schema, "issue", spec.Issue{}},

	{plan.Schema, "", plan.Plan{}},
	{plan.Schema, "target", plan.Target{}},
	{plan.Schema, "var", plan.Var{}},
	{plan.Schema, "source", plan.Source{}},
	{plan.Schema, "scenario", plan.Scenario{}},
	{plan.Schema, "step", plan.Step{}},
	{plan.Schema, "pair", plan.Pair{}},
	{plan.Schema, "block", plan.Block{}},
	{plan.Schema, "param", plan.Param{}},
	{plan.Schema, "use", plan.Use{}},
	{plan.Schema, "group", plan.Group{}},
	{plan.Schema, "requires", plan.Requires{}},
	{plan.Schema, "request", plan.Request{}},
	{plan.Schema, "body", plan.Body{}},
	{plan.Schema, "ui", plan.UI{}},
	{plan.Schema, "ui_target", plan.UITarget{}},
	{plan.Schema, "cli", plan.CLI{}},
	{plan.Schema, "wait", plan.Wait{}},
	{plan.Schema, "native", plan.Native{}},
	{plan.Schema, "sql", plan.SQL{}},
	{plan.Schema, "seed", plan.Seed{}},
	{plan.Schema, "data", plan.Data{}},
	{plan.Schema, "live", plan.Live{}},
	{plan.Schema, "live_action", plan.LiveAction{}},
	{plan.Schema, "speed", plan.Speed{}},
	{plan.Schema, "app", plan.App{}},
	{plan.Schema, "speed_start", plan.Start{}},
	{plan.Schema, "speed_message", plan.SpeedMessage{}},
	{plan.Schema, "eventually", plan.Eventually{}},
	{plan.Schema, "expect", plan.Expect{}},
	{plan.Schema, "capture", plan.Capture{}},
	{plan.Schema, "retry", plan.Retry{}},

	{run.Schema, "", run.Report{}},
	{run.Schema, "plan_ref", run.PlanRef{}},
	{run.Schema, "summary", run.Summary{}},
	{run.Schema, "scenario", run.Scenario{}},
	{run.Schema, "step", run.Step{}},
	{run.Schema, "expect_result", run.ExpectResult{}},
	{run.Schema, "captured", run.Captured{}},
	{run.Schema, "response", run.Response{}},
	{run.Schema, "query", run.Query{}},
	{run.Schema, "live", run.Live{}},
	{run.Schema, "message", run.Message{}},
	{run.Schema, "speed", run.Speed{}},
	{run.Schema, "speed_round", run.SpeedRound{}},
	{run.Schema, "pair", run.Pair{}},
	{run.Schema, "attachment", run.Attachment{}},
	{run.Schema, "recording", run.Recording{}},
	{run.Schema, "environment", run.Environment{}},
	{run.Schema, "env_part", run.EnvPart{}},
	{run.Schema, "env_data", run.EnvData{}},
	{run.Schema, "health_change", run.HealthChange{}},
	{run.Schema, "usage", usage.Record{}},
	{run.Schema, "usage_session", usage.Session{}},
	{run.Schema, "model_use", usage.ModelUse{}},
	{run.Schema, "tokens", usage.Tokens{}},
	{run.Schema, "usage_ci", usage.CI{}},
	{run.Schema, "mutation", mutate.Result{}},
	{run.Schema, "mutant", mutate.Mutant{}},
	{run.Schema, "mutation_requirement", mutate.Requirement{}},
	{replay.Schema, "", replay.Replay{}},
	{replay.Schema, "request", replay.Request{}},
	{replay.Schema, "stop", replay.Stop{}},
	{replay.Schema, "var", replay.Var{}},
	{replay.Schema, "source", replay.Source{}},
}

// TestSchemasMatchGoTypes fails when a Go type and its JSON Schema drift
// apart: a field added on one side only, a required field that the Go
// type may leave out, or a different JSON type.
func TestSchemasMatchGoTypes(t *testing.T) {
	covered := map[string]map[string]bool{}
	for _, sh := range shapes {
		root := loadSchema(t, sh.schema)
		obj := root
		if sh.def != "" {
			obj = defs(root)[sh.def]
			if obj == nil {
				t.Errorf("%s: no $defs/%s for %T", sh.schema, sh.def, sh.typ)
				continue
			}
		}
		if covered[sh.schema] == nil {
			covered[sh.schema] = map[string]bool{}
		}
		covered[sh.schema][sh.def] = true
		where := sh.schema + "#" + sh.def

		props, _ := obj["properties"].(map[string]any)
		required := map[string]bool{}
		for _, r := range asList(obj["required"]) {
			required[r.(string)] = true
		}
		rt := reflect.TypeOf(sh.typ)
		goFields := map[string]bool{}
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			goFields[name] = true
			p, ok := props[name].(map[string]any)
			if !ok {
				t.Errorf("%s: Go field %s.%s (%q) is not in the schema", where, rt.Name(), f.Name, name)
				continue
			}
			omit := strings.Contains(opts, "omitempty")
			if required[name] && omit {
				t.Errorf("%s: %q is required in the schema but omitempty in Go", where, name)
			}
			if !required[name] && !omit {
				t.Errorf("%s: %q is always written by Go but not required in the schema", where, name)
			}
			if want := jsonType(f.Type); want != "" {
				got, _ := p["type"].(string)
				if ref, ok := p["$ref"].(string); ok && got == "" {
					got, _ = defs(root)[strings.TrimPrefix(ref, "#/$defs/")]["type"].(string)
				}
				if got == "" && p["const"] != nil {
					got = "string"
				}
				if got != want {
					t.Errorf("%s: %q is %q in the schema but %q in Go", where, name, got, want)
				}
			}
		}
		for name := range props {
			if !goFields[name] {
				t.Errorf("%s: schema field %q has no Go field in %s", where, name, rt.Name())
			}
		}
	}
	for id := range schema.Names {
		for name := range defs(loadSchema(t, id)) {
			if name != "id" && !covered[id][name] {
				t.Errorf("%s: $defs/%s has no Go type in the drift test", id, name)
			}
		}
	}
}

func jsonType(t reflect.Type) string {
	if t == reflect.TypeOf(json.RawMessage{}) {
		return "" // any JSON value
	}
	if t == reflect.TypeOf(time.Time{}) {
		return "string"
	}
	switch t.Kind() {
	case reflect.Interface:
		return "" // any JSON value, like under_test's "all" or a list
	case reflect.Pointer:
		return jsonType(t.Elem())
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Slice:
		return "array"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int64, reflect.Uint, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	}
	return "?"
}

func loadSchema(t *testing.T, id string) map[string]any {
	t.Helper()
	b, err := schema.Raw(id)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func defs(root map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	d, _ := root["$defs"].(map[string]any)
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out[k], _ = d[k].(map[string]any)
	}
	return out
}

func asList(v any) []any { l, _ := v.([]any); return l }

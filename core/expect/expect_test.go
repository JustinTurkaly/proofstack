package expect

import (
	"encoding/json"
	"testing"
)

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		op, want string
		not      bool
		actual   any
		pass     bool
	}{
		{"equals", `2`, false, 2.0, true},
		{"equals", `2`, false, "2", false},
		{"equals", `{"a":1,"b":[true,null]}`, false, map[string]any{"b": []any{true, nil}, "a": 1.0}, true},
		{"equals", `"x"`, true, "y", true},
		{"contains", `"Ki"`, false, "Kit", true},
		{"contains", `"Kip"`, false, []any{"Kit", "Kip"}, true},
		{"contains", `"Kop"`, false, []any{"Kit", "Kip"}, false},
		{"matches", `"^K.t$"`, false, "Kit", true},
		{"exists", ``, false, nil, false},
		{"exists", ``, true, nil, true},
		{"exists", ``, false, false, true},
		{"count", `2`, false, []any{1.0, 2.0}, true},
		{"count", `2`, false, "ab", false},
		{"less_than", `3`, false, 2.5, true},
		{"greater_than", `3`, false, 2.5, false},
		{"at_least", `9`, false, 9.0, true},
		{"at_most", `0.1`, false, 0.1, true},
		{"greater_than", `0.1`, false, 0.1, false},
		{"less_than", `0.1`, false, float32(0.1), false},
		{"at_most", `9`, false, 9.5, false},
		{"starts_with", `"Ki"`, false, "Kit", true},
		{"ends_with", `"t"`, false, "Kit", true},
		{"is_empty", ``, false, []any{}, true},
		{"is_empty", ``, false, "", true},
		{"is_empty", ``, false, "a", false},
		{"is_type", `"boolean"`, false, true, true},
		{"is_type", `"integer"`, false, 2.0, true},
		{"is_type", `"integer"`, false, 2.5, false},
		{"is_type", `"float"`, false, 2.5, true},
		{"is_type", `"collection"`, false, map[string]any{}, true},
		{"is_type", `"null"`, false, nil, true},
	} {
		var want json.RawMessage
		if c.want != "" {
			want = json.RawMessage(c.want)
		}
		r := Check(c.op, want, c.not, c.actual)
		if r.Passed != c.pass {
			t.Errorf("%s %s (not %v) on %#v: passed %v, want %v (%s)", c.op, c.want, c.not, c.actual, r.Passed, c.pass, r.Message)
		}
	}
}

func TestUnknownOp(t *testing.T) {
	if r := Check("teleport", nil, false, 1.0); r.Passed || r.Message == "" {
		t.Errorf("an unknown op passed or gave no message: %+v", r)
	}
}

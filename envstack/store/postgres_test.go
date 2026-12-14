package store

import (
	"encoding/json"
	"testing"
)

func TestPGText(t *testing.T) {
	for _, c := range []struct {
		v    any
		typ  string
		want any
	}{
		{"a", "text", "a"},
		{12.5, "numeric(12,2)", "12.5"},
		{true, "boolean", "true"},
		{nil, "text", nil},
		{[]any{"a", `b "q`, nil}, "text[]", `{"a","b \"q",NULL}`},
		{[]any{1.0, 2.0}, "jsonb", "[1,2]"},
		{map[string]any{"k": "v"}, "jsonb", `{"k":"v"}`},
		{"42", "jsonb", `"42"`},
		{json.Number("9007199254740993"), "bigint", "9007199254740993"},
	} {
		got, err := pgText(c.v, c.typ)
		if err != nil || got != c.want {
			t.Errorf("pgText(%v, %s) = %v, %v; want %v", c.v, c.typ, got, err, c.want)
		}
	}
}

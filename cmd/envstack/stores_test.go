package main

import (
	"reflect"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	pos, flags := splitArgs([]string{"--file", "x.yaml", "db.app.t", "-", "--instance", "two"})
	if !reflect.DeepEqual(pos, []string{"db.app.t", "-"}) || !reflect.DeepEqual(flags, []string{"--file", "x.yaml", "--instance", "two"}) {
		t.Fatalf("got %q %q", pos, flags)
	}
}

func TestParseRecords(t *testing.T) {
	if r, single, err := parseRecords([]byte(` {"a":1} `)); err != nil || !single || len(r) != 1 {
		t.Fatalf("object: %v %v %v", r, single, err)
	}
	if r, single, err := parseRecords([]byte(`[{"a":1},{"b":2}]`)); err != nil || single || len(r) != 2 {
		t.Fatalf("list: %v %v %v", r, single, err)
	}
	for _, bad := range []string{`[]`, `[1]`, `"x"`, `null`, `{`} {
		if _, _, err := parseRecords([]byte(bad)); err == nil {
			t.Fatalf("%s: want an error", bad)
		}
	}
}

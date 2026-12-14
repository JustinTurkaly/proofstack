package schema

import (
	"strings"
	"testing"
)

func TestValidateWith(t *testing.T) {
	s := []byte(`{
	  "type": "object",
	  "properties": {"name": {"type": "string"}},
	  "propertyNames": {"type": "string", "pattern": "^[a-z]+$", "x-fix": "use lower case letters"},
	  "additionalProperties": {"type": "integer"},
	  "anyOf": [{"required": ["name"]}, {"required": ["id"]}],
	  "x-anyof-message": "has no name or id", "x-anyof-fix": "add name or id"
	}`)
	cases := []struct {
		doc  string
		want []string // "path: fix" fragments, in order
	}{
		{`{"name": "a", "count": 3}`, nil},
		{`{"name": "a", "count": "3"}`, []string{"$.count: use an integer"}},
		{`{"name": "a", "Bad": 1}`, []string{"$.Bad: use lower case letters"}},
		{`{"count": 1}`, []string{"$: add name or id"}},
	}
	for _, c := range cases {
		errs, err := ValidateWith(s, []byte(c.doc))
		if err != nil {
			t.Fatal(err)
		}
		if len(errs) != len(c.want) {
			t.Fatalf("%s: want %d errors, got %v", c.doc, len(c.want), errs)
		}
		for i, w := range c.want {
			path, fix, _ := strings.Cut(w, ": ")
			if errs[i].Path != path || !strings.Contains(errs[i].Fix, fix) {
				t.Errorf("%s: want %s, got %s", c.doc, w, errs[i])
			}
		}
	}
	if _, err := ValidateWith([]byte(`not json`), []byte(`{}`)); err == nil {
		t.Fatal("want an error for a schema that isn't JSON")
	}
}

// The bundled schemas still check the same way after the refactor.
func TestValidateAsUnchanged(t *testing.T) {
	errs, err := ValidateAs("proofstack.plan/v1", []byte(`{"schema":"proofstack.plan/v1","title":"t","scenarios":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) == 0 {
		t.Fatal("want errors for an empty scenarios list")
	}
}

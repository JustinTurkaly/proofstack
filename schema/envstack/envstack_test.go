package envstack

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestExamplesAreValid(t *testing.T) {
	for file, id := range map[string]string{
		"testdata/layered.json":   Stack,
		"testdata/generated.json": Stack,
		"testdata/report.json":    Report,
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := ValidateAs(id, b)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range errs {
			t.Errorf("%s: %s", file, e)
		}
	}
}

func TestSchemasAreJSON(t *testing.T) {
	for _, short := range ShortNames() {
		b, err := Raw(short)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%s: %v", short, err)
		}
	}
}

// Each mistake an agent is likely to make comes back with the path and a
// fix that names what to write.
func TestStackMistakes(t *testing.T) {
	cases := []struct {
		name, doc, path, fix string
	}{
		{"missing name", `{"version":1}`, "$.name", `add "name"`},
		{"wrong version", `{"version":2,"name":"a"}`, "$.version", "set it to 1"},
		{"typo at the top", `{"version":1,"name":"a","servcies":{}}`, "$.servcies", `did you mean "services"`},
		{"service with nothing to run", `{"version":1,"name":"a","services":{"api":{"needs":["db"]}}}`, "$.services.api", "add go: ./cmd/NAME"},
		{"bad service name", `{"version":1,"name":"a","services":{"My API":{"go":"./cmd/api"}}}`, "$.services.My API", "lower case"},
		{"typo in a service", `{"version":1,"name":"a","services":{"api":{"go":"./cmd/api","ready":{"htp":"/healthz"}}}}`, "$.services.api.ready.htp", `did you mean "http"`},
		{"ready with nothing to check", `{"version":1,"name":"a","services":{"api":{"go":"./cmd/api","ready":{"timeout":"5s"}}}}`, "$.services.api.ready", "add http: /healthz"},
		{"bad duration", `{"version":1,"name":"a","services":{"api":{"go":"./cmd/api","ready":{"http":"/","timeout":"5 seconds"}}}}`, "$.services.api.ready.timeout", "like 500ms"},
		{"unknown preset", `{"version":1,"name":"a","dependencies":{"db":{"preset":"postgress"}}}`, "$.dependencies.db.preset", `did you mean "postgres"`},
		{"surface check with no method", `{"version":1,"name":"a","surfaces":{"ui":{"url":"x","checks":[{"http":"/"}]}}}`, "$.surfaces.ui.checks[0].http", "method and a path"},
		{"unknown mode", `{"version":1,"name":"a","profiles":{"p":{"under_test":"all","modes":{"db":"fake"}}}}`, "$.profiles.p.modes.db", "use one of"},
		{"under_test as a bare string", `{"version":1,"name":"a","profiles":{"p":{"under_test":"api"}}}`, "$.profiles.p.under_test", "use all, or a list"},
		{"config with no way in", `{"version":1,"name":"a","services":{"api":{"go":"./cmd/api","config":{"file":"config/local.yaml","pass":{}}}}}`, "$.services.api.config.pass", "env: CONFIG_FILE"},
		{"native block with nothing to run", `{"version":1,"name":"a","dependencies":{"db":{"native":{"env":{"A":"b"}}}}}`, "$.dependencies.db.native", "recipe: postgres"},
		{"unknown recipe", `{"version":1,"name":"a","dependencies":{"db":{"native":{"recipe":"postgress"}}}}`, "$.dependencies.db.native.recipe", `did you mean "postgres"`},
		{"env value that is a list", `{"version":1,"name":"a","services":{"api":{"go":"./cmd/api","env":{"A":["x"]}}}}`, "$.services.api.env.A", "string, number"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs, err := ValidateAs(Stack, []byte(c.doc))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range errs {
				if e.Path == c.path && strings.Contains(e.Fix, c.fix) {
					return
				}
			}
			t.Fatalf("want an error at %s with a fix containing %q, got %v", c.path, c.fix, errs)
		})
	}
}

func TestReportMistakes(t *testing.T) {
	errs, err := ValidateAs(Report, []byte(`{"schema":"envstack.report/v1","stack":"a","instance":"main","healthy":true,
		"services":[{"name":"api","state":"up"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 1 || errs[0].Path != "$.services[0].state" {
		t.Fatalf("want one error at $.services[0].state, got %v", errs)
	}
}

func TestUnknownSchema(t *testing.T) {
	if _, err := Raw("nothing"); err == nil {
		t.Fatal("want an error for a schema that doesn't exist yet")
	}
}

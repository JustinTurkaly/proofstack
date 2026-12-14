package stackfile

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveProfile(t *testing.T) {
	f := mustLoad(t, "testdata/layered/envstack.yaml")
	e, err := f.Profile("console")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range e.Parts {
		got[c.Name] = c.Mode + ": " + c.Reason
	}
	want := map[string]string{
		"console":     "real: under test",
		"postgres":    "real: needed by console",
		"pulsar-init": "real: needed by console",
		"aerospike":   "stub: needed by console, stub by profile console",
	}
	if len(got) != len(want) {
		t.Errorf("parts = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if strings.Join(e.NotNeeded, ",") != "platforms,pulsar,integration,platformsim,web" {
		t.Errorf("not needed = %v", e.NotNeeded)
	}
	if strings.Join(e.Surfaces, ",") != "console-api" {
		t.Errorf("surfaces = %v", e.Surfaces)
	}
	p, err := planWith(f, e)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Services) != 1 || p.Services[0].Name != "console" {
		t.Fatalf("services = %+v", p.Services)
	}
	if _, ok := p.Services[0].Config.Set["aerospike.hosts"]; ok {
		t.Errorf("aerospike.hosts is set for a stub with no address: %v", p.Services[0].Config.Set)
	}
	if _, ok := p.Outputs["base_url"]; ok {
		t.Errorf("base_url points at web, which doesn't start: %v", p.Outputs)
	}
	if p.Outputs["console_url"] != "http://127.0.0.1:8081" {
		t.Errorf("outputs = %v", p.Outputs)
	}
}

func TestResolveMockFallback(t *testing.T) {
	f := mustLoad(t, "testdata/layered/envstack.yaml")
	e, err := f.Resolve(&Requires{UnderTest: []any{"integration"}}, "requires plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c := e.Part("platforms"); c == nil || c.Mode != Mock {
		t.Errorf("platforms = %+v, want mock", c)
	}
	p, err := planWith(f, e)
	if err != nil {
		t.Fatal(err)
	}
	if p.Services[0].Env["PLATFORMS_URL"] != "http://127.0.0.1:40001" {
		t.Errorf("env = %v", p.Services[0].Env)
	}
}

func TestResolveProblems(t *testing.T) {
	f := mustLoad(t, "testdata/layered/envstack.yaml")
	for _, tc := range []struct {
		r    Requires
		want string
	}{
		{Requires{UnderTest: []any{"console"}, Modes: map[string]string{"postgres": "mock"}}, "asks for postgres as mock, and postgres supports real"},
		{Requires{UnderTest: []any{"postgres"}}, "a dependency; only the repo's own services are under test"},
		{Requires{UnderTest: []any{"console"}, Modes: map[string]string{"console": "stub"}}, "asks for console as stub, and console supports real"},
		{Requires{UnderTest: []any{"consol"}}, "isn't a service"},
		{Requires{Profile: "nope"}, "names profile \"nope\""},
		{Requires{UnderTest: []any{"console"}, Surfaces: []string{"ui"}}, "points at web, and web doesn't run real here"},
		{Requires{Stack: "other", UnderTest: "all"}, "is for stack \"other\""},
		{Requires{UnderTest: []any{}}, "is an empty list"},
	} {
		_, err := f.Resolve(&tc.r, "requires plan.yaml")
		var se *Error
		if !errors.As(err, &se) || !strings.Contains(se.Problems[0].Message, tc.want) {
			t.Errorf("%+v: err = %v, want %q", tc.r, err, tc.want)
		}
	}
}

func TestResolveAllWithMock(t *testing.T) {
	f := mustLoad(t, "../../examples/envstack-modes/stack/envstack.yaml")
	e, err := f.Resolve(&Requires{UnderTest: "all", Modes: map[string]string{"billing": "mock"}}, "profile x")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range e.UnderTest {
		if n == "billing" {
			t.Errorf("under test = %v; a mocked service isn't under test", e.UnderTest)
		}
	}
}

func TestStale(t *testing.T) {
	f := mustLoad(t, "testdata/layered/envstack.yaml")
	e := f.Everything()
	if why := e.Stale(f); why != "" {
		t.Fatalf("fresh environment is stale: %s", why)
	}
	e.Surfaces = append(e.Surfaces, "gone")
	if why := e.Stale(f); !strings.Contains(why, "surface gone") {
		t.Errorf("stale = %q", why)
	}
}

func mustLoad(t *testing.T, path string) *File {
	t.Helper()
	t.Setenv("PULSAR_ADMIN_PORT", "")
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func planWith(f *File, e *Environment) (*Plan, error) {
	o := fixedPorts()
	o.Env = e
	return f.Plan(o)
}

package stackfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const goodCompose = `services:
  db:
    image: postgres:16
    ports: ["5432:5432"]
    healthcheck: { test: ["CMD", "pg_isready"] }
  broker:
    image: apachepulsar/pulsar:4.0.4
    ports: ["6650:6650", "18080:8080"]
    healthcheck: { test: ["CMD", "true"] }
  init:
    image: busybox
    restart: "no"
`

// write puts a stack file and, if given, a compose file in a new folder.
func write(t *testing.T, stack, compose string) string {
	t.Helper()
	dir := t.TempDir()
	if compose != "" {
		if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, DefaultName)
	if err := os.WriteFile(p, []byte(stack), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func fixedPorts() PlanOptions {
	n := 40000
	return PlanOptions{
		FreePort:  func() (int, error) { n++; return n, nil },
		LookupEnv: func(string) (string, bool) { return "", false },
	}
}

func TestLayeredExample(t *testing.T) {
	t.Setenv("PULSAR_ADMIN_PORT", "")
	f, err := Load("testdata/layered/envstack.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Plan(fixedPorts())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		t.Fatal(err)
	}
	got := buf.Bytes()
	golden := "testdata/layered/plan.golden.json"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(want)) != strings.TrimSpace(string(got)) {
		t.Errorf("plan differs from %s; run UPDATE_GOLDEN=1 go test ./envstack/stackfile and read the diff\n%s", golden, got)
	}
}

func TestPlanDetails(t *testing.T) {
	f, err := Load("testdata/layered/envstack.yaml")
	if err != nil {
		t.Fatal(err)
	}
	o := fixedPorts()
	o.LookupEnv = func(k string) (string, bool) {
		return map[string]string{"PULSAR_ADMIN_PORT": "18079", "DEMO_ADMIN_TOKEN": "s3cret"}[k], true
	}
	p, err := f.Plan(o)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range p.Services {
		order = append(order, s.Name)
	}
	if strings.Join(order, ",") != "console,integration,platformsim,web" {
		t.Errorf("start order = %v", order)
	}
	if p.Services[3].Step != 2 {
		t.Errorf("web should start on step 2, after console; got %d", p.Services[3].Step)
	}
	console := p.Services[0]
	if console.Env["SEED_ADMIN_TOKEN"] != "••••" {
		t.Errorf("secret-looking env not masked: %q", console.Env["SEED_ADMIN_TOKEN"])
	}
	if !strings.Contains(console.Env["DATABASE_URL"], "postgres:••••@") {
		t.Errorf("URL password not masked: %q", console.Env["DATABASE_URL"])
	}
	o.Reveal = true
	p, _ = f.Plan(o)
	if p.Services[0].Env["SEED_ADMIN_TOKEN"] != "s3cret" || !strings.Contains(p.Services[0].Env["DATABASE_URL"], ":demo@") {
		t.Errorf("Reveal should keep values: %v", p.Services[0].Env)
	}
	// The published port comes from the compose file even though it is
	// written with a Compose variable.
	t.Setenv("PULSAR_ADMIN_PORT", "18079")
	f, _ = Load("testdata/layered/envstack.yaml")
	p, _ = f.Plan(fixedPorts())
	for _, d := range p.Dependencies {
		if d.Name == "pulsar" && d.AdminURL != "http://127.0.0.1:18079" {
			t.Errorf("pulsar admin_url = %q", d.AdminURL)
		}
	}
	// A port Compose picks resolves once the stack is up.
	o = fixedPorts()
	o.PublishedPort = func(dep string, c int) (int, bool) { return 49000 + c, dep == "aerospike" }
	p, _ = f.Plan(o)
	for _, d := range p.Dependencies {
		if d.Name == "aerospike" && d.URL != "127.0.0.1:52000" {
			t.Errorf("aerospike url = %q", d.URL)
		}
	}
}

func TestNeverWritesCompose(t *testing.T) {
	before, _ := os.ReadFile("testdata/layered/compose.yaml")
	f, err := Load("testdata/layered/envstack.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Plan(fixedPorts()); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile("testdata/layered/compose.yaml")
	if string(before) != string(after) {
		t.Error("the compose file changed")
	}
}

func TestProblems(t *testing.T) {
	cases := []struct {
		name, stack, compose string
		want                 []string // substrings of "line N: message", one per problem in order
	}{
		{"not yaml", "version: 1\nname: [x\n", "", []string{"isn't valid YAML: did not find"}},
		{"empty", "", "", []string{"line 1: is empty"}},
		{"schema with lines", "version: 1\nname: demo\nservices:\n  api:\n    go: ./cmd/api\n    redy: { http: /h }\n  web:\n    port: 80\n", "",
			[]string{"line 6:", "line 7:"}},
		{"missing dependency", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\n  pulsar: {}\n", goodCompose,
			[]string{"line 6: is not a service in compose.yaml"}},
		{"compose missing", "version: 1\nname: demo\ncompose: nope.yaml\n", "", []string{"line 3: names \"nope.yaml\", which can't be read"}},
		{"compose outside repo", "version: 1\nname: demo\ncompose: ../x.yaml\n", "", []string{"which is outside the repo"}},
		{"unknown need", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\nservices:\n  api:\n    go: ./cmd/api\n    needs: [dbb]\n", goodCompose,
			[]string{"line 9: needs \"dbb\", which is neither"}},
		{"unknown reference", "version: 1\nname: demo\nservices:\n  api:\n    go: ./cmd/api\n    env:\n      A: ${nope.url}\n", "",
			[]string{"line 7: ${nope.url} names nope, which is neither"}},
		{"bad reference", "version: 1\nname: demo\nservices:\n  api:\n    go: ./cmd/api\n    env:\n      A: ${a.b.c.d}\n", "",
			[]string{"line 7: ${a.b.c.d} isn't a reference"}},
		{"port N on a service", "version: 1\nname: demo\nservices:\n  api:\n    go: ./cmd/api\n    env: { A: \"${port.80}\" }\n", "",
			[]string{"is a dependency's published port"}},
		{"port on a dependency", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db:\n    url: x:${port}\n", goodCompose,
			[]string{"line 6: ${port} is a service's own port"}},
		{"unpublished port", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db:\n    url: x:${port.5433}\n", goodCompose,
			[]string{"db doesn't publish container port 5433 in compose.yaml (it publishes 5432)"}},
		{"dependency field", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\nservices:\n  api:\n    go: ./cmd/api\n    env: { A: \"${db.url}\", B: \"${db.port}\" }\n", goodCompose,
			[]string{"${db.url}: db has no url", "${db.port}: a dependency has a port per container port"}},
		{"surface with port", "version: 1\nname: demo\nsurfaces:\n  ui:\n    url: http://${host}:${port}\n    checks: [{ http: GET / }]\n", "",
			[]string{"line 5: ${port} belongs to a component"}},
		{"mixed modes", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db:\n    preset: postgres\n", goodCompose,
			[]string{"line 5: has image or preset, but the stack file also names a compose file"}},
		{"nothing to run", "version: 1\nname: demo\ndependencies:\n  db:\n    url: x\n", "",
			[]string{"line 4: has nothing to run"}},
		{"cycle", "version: 1\nname: demo\nservices:\n  a:\n    go: ./a\n    needs: [b]\n  b:\n    go: ./b\n    needs: [c]\n  c:\n    go: ./c\n    needs: [a]\n", "",
			[]string{"line 6: needs form a cycle: a → b → c → a"}},
		{"self need", "version: 1\nname: demo\nservices:\n  a:\n    go: ./a\n    needs: [a]\n", "",
			[]string{"needs form a cycle: a → a"}},
		{"bad compose port", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\n", "services:\n  db:\n    image: x\n    ports: [\"8000-8010:8000-8010\"]\n    healthcheck: { test: [CMD, \"true\"] }\n",
			[]string{"line 4: service db: port 8000-8010:8000-8010 is a port range"}},
		{"no false port problems when compose is missing", "version: 1\nname: demo\ncompose: nope.yaml\ndependencies:\n  db:\n    url: x:${port.5432}\n", "",
			[]string{"names \"nope.yaml\", which can't be read"}},
		{"reserved name", "version: 1\nname: demo\nservices:\n  env:\n    go: ./e\n", "",
			[]string{"line 4: is named \"env\""}},
		{"same name twice", "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\nservices:\n  db:\n    go: ./d\n", goodCompose,
			[]string{"line 7: \"db\" is both a dependency and a service"}},
		{"reference in a ready check", "version: 1\nname: demo\nservices:\n  api:\n    go: ./a\n    ready: { http: \"http://${nope.host}/h\" }\n", "",
			[]string{"line 6: ${nope.host} names nope"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(write(t, c.stack, c.compose))
			var se *Error
			if !errors.As(err, &se) {
				t.Fatalf("want *Error, got %v", err)
			}
			if len(se.Problems) != len(c.want) {
				t.Fatalf("want %d problems, got %d: %v", len(c.want), len(se.Problems), se.Problems)
			}
			for i, p := range se.Problems {
				got := p.Message
				if p.Line > 0 {
					got = "line " + itoa(p.Line) + ": " + got
				}
				if !strings.Contains(got, c.want[i]) {
					t.Errorf("problem %d = %q, want it to contain %q", i, got, c.want[i])
				}
				if p.Fix == "" {
					t.Errorf("problem %d has no fix", i)
				}
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	stack := "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  init: {}\nservices:\n  api:\n    go: ./api\n  web:\n    go: ./web\n    env: { API: \"${api.url}\" }\n"
	f, err := Load(write(t, stack, goodCompose))
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, w := range f.Warnings {
		msgs = append(msgs, w.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"init has no healthcheck", "web uses api but doesn't need it"} {
		if !strings.Contains(all, want) {
			t.Errorf("warnings %q lack %q", all, want)
		}
	}
	p, _ := f.Plan(fixedPorts())
	if p.Dependencies[0].Wait != "started" {
		t.Errorf("a dependency with no healthcheck waits for %q, want started", p.Dependencies[0].Wait)
	}
}

func TestGenerated(t *testing.T) {
	stack := `version: 1
name: newapp
dependencies:
  postgres:
    preset: postgres
    url: postgres://postgres:dev@${host}:${port.5432}
  billing-mock:
    image: wiremock/wiremock:3.9.1
    ports: [8080]
services:
  api:
    go: ./cmd/api
    needs: [postgres, billing-mock]
    env:
      DB: ${postgres.url}
      BILLING: http://${billing-mock.host}:${billing-mock.port.8080}
`
	f, err := Load(write(t, stack, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !f.Generated() {
		t.Error("want generated mode")
	}
	p, err := f.Plan(fixedPorts())
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode != "generated" {
		t.Errorf("mode = %s", p.Mode)
	}
	env := p.Services[0].Env
	if env["DB"] != "postgres://postgres:••••@127.0.0.1:40002" || env["BILLING"] != "http://127.0.0.1:40001" {
		t.Errorf("env = %v", env)
	}
}

func TestMissingEnv(t *testing.T) {
	stack := "version: 1\nname: demo\nservices:\n  api:\n    go: ./api\n    env: { API_KEY: \"${env.DEMO_KEY}\", B: \"${env.DEMO_B:-fallback}\", C: \"$${literal}\" }\n"
	f, err := Load(write(t, stack, ""))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Plan(fixedPorts())
	var me *MissingEnvError
	if !errors.As(err, &me) || me.Name != "DEMO_KEY" {
		t.Fatalf("want MissingEnvError for DEMO_KEY, got %v", err)
	}
	o := fixedPorts()
	o.LookupEnv = func(k string) (string, bool) { return "x", k == "DEMO_KEY" }
	p, err := f.Plan(o)
	if err != nil {
		t.Fatal(err)
	}
	env := p.Services[0].Env
	if env["API_KEY"] != "••••" || env["B"] != "fallback" || env["C"] != "${literal}" {
		t.Errorf("env = %v", env)
	}
}

func TestDotEnv(t *testing.T) {
	compose := "services:\n  db:\n    image: x\n    ports: [\"${DEMO_DB_PORT:-5432}:5432\"]\n    healthcheck: { test: [CMD, \"true\"] }\n"
	stack := "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db:\n    url: x:${port.5432}\n"
	path := write(t, stack, compose)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".env"), []byte("# ports\nexport DEMO_DB_PORT=\"15432\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := f.Plan(fixedPorts())
	if p.Dependencies[0].URL != "x:15432" {
		t.Errorf("url = %q, want the port from .env", p.Dependencies[0].URL)
	}
}

func TestReviewFixes(t *testing.T) {
	// A port Envstack can't read is fine on a service the stack doesn't use.
	compose := goodCompose + "  ftp:\n    image: x\n    ports: [\"21000-21010:21000-21010\"]\n"
	if _, err := Load(write(t, "version: 1\nname: demo\ncompose: compose.yaml\ndependencies:\n  db: {}\n", compose)); err != nil {
		t.Errorf("unused service's port range stopped the stack: %v", err)
	}

	// Commands, ready checks and surfaces are masked and resolved too.
	stack := `version: 1
name: demo
compose: compose.yaml
dependencies:
  db:
    url: postgres://u:secret@${host}:${port.5432}
services:
  api:
    go: ./a
    command: [--db, "${db.url}", "echo $$", "$${literal}"]
    ready: { http: "http://${host}:${port}/h" }
surfaces:
  db-admin:
    url: http://admin:secret@${host}:9000
    checks: [{ http: GET / }]
`
	f, err := Load(write(t, stack, goodCompose))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Plan(fixedPorts())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "secret") {
		t.Errorf("a password shows in the plan: %s", b)
	}
	api := p.Services[0]
	if got := strings.Join(api.Command, " "); got != ".envstack/main/bin/api --db postgres://u:••••@127.0.0.1:5432 echo $$ ${literal}" {
		t.Errorf("command = %q", got)
	}
	if api.Ready.HTTP != "http://127.0.0.1:40001/h" {
		t.Errorf("ready = %q", api.Ready.HTTP)
	}

	// Generated mode: a mock-only dependency gets a WireMock URL, and a
	// fixed host port is kept.
	stack = `version: 1
name: newapp
dependencies:
  db:
    preset: postgres
    ports: ["15432:5432"]
    url: postgres://${host}:${port.5432}
  billing:
    mock: { wiremock: mocks/billing }
services:
  api:
    go: ./a
    needs: [db, billing]
    env: { BILLING: "${billing.url}", DB: "${db.url}" }
`
	f, err = Load(write(t, stack, ""))
	if err != nil {
		t.Fatal(err)
	}
	p, err = f.Plan(fixedPorts())
	if err != nil {
		t.Fatal(err)
	}
	env := p.Services[0].Env
	if env["BILLING"] != "http://127.0.0.1:40001" || env["DB"] != "postgres://127.0.0.1:15432" {
		t.Errorf("env = %v", env)
	}
	if p.Dependencies[0].Name != "billing" || p.Dependencies[0].Mode != "mock" {
		t.Errorf("billing = %+v", p.Dependencies[0])
	}
}

func TestDotEnvComments(t *testing.T) {
	got := readDotEnvString("A=1 # one\nB=\"2 # two\"\nC='3'\n# D=4\nE=a#b\n")
	want := map[string]string{"A": "1", "B": "2 # two", "C": "3", "E": "a#b"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["# D"]; ok || len(got) != len(want) {
		t.Errorf("got %v", got)
	}
}

func readDotEnvString(s string) map[string]string {
	dir, _ := os.MkdirTemp("", "dotenv")
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, ".env")
	_ = os.WriteFile(p, []byte(s), 0o644)
	return readDotEnv(p)
}

func TestNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "envstack.yaml"))
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("want NotFoundError, got %v", err)
	}
}

func TestAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 9; i++ {
		b.WriteString("a" + itoa(i) + ": &a" + itoa(i) + " [")
		for j := 0; j < 10; j++ {
			if j > 0 {
				b.WriteString(", ")
			}
			b.WriteString("*a" + itoa(i-1))
		}
		b.WriteString("]\n")
	}
	_, _, err := parseYAML([]byte(b.String()))
	if err == nil || !strings.Contains(err.Error(), "too many values") {
		t.Fatalf("want a too-many-values error, got %v", err)
	}
}

func TestComposePort(t *testing.T) {
	cases := []struct {
		in        any
		cont, pub int
		bad       bool
	}{
		{"5432:5432", 5432, 5432, false},
		{"127.0.0.1:15432:5432", 5432, 15432, false},
		{"127.0.0.1::5432", 5432, 0, false},
		{"3000", 3000, 0, false},
		{json.Number("3000"), 3000, 0, false},
		{"6650:6650/tcp", 6650, 6650, false},
		{map[string]any{"target": json.Number("8080"), "published": "18080"}, 8080, 18080, false},
		{map[string]any{"target": json.Number("8080")}, 8080, 0, false},
		{"8000-8010:8000-8010", 0, 0, true},
		{"x:y", 0, 0, true},
		{map[string]any{"published": "1"}, 0, 0, true},
	}
	for _, c := range cases {
		cont, pub, err := composePort(c.in)
		if (err != nil) != c.bad || cont != c.cont || pub != c.pub {
			t.Errorf("composePort(%v) = %d, %d, %v", c.in, cont, pub, err)
		}
	}
}

func TestMaskURLPasswords(t *testing.T) {
	cases := map[string]string{
		"postgres://u:p@h:5/db":            "postgres://u:••••@h:5/db",
		"postgres://u@h/db":                "postgres://u@h/db",
		"http://h/a@b":                     "http://h/a@b",
		"a=redis://:pw@h b=amqp://x:y@z/v": "a=redis://:••••@h b=amqp://x:••••@z/v",
		"plain":                            "plain",
	}
	for in, want := range cases {
		if got := maskURLPasswords(in); got != want {
			t.Errorf("maskURLPasswords(%q) = %q, want %q", in, got, want)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

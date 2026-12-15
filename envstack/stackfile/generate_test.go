package stackfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const genStack = `version: 1
name: gen
dependencies:
  db:
    preset: postgres
    env: { POSTGRES_DB: shop }
  cache:
    preset: redis
    version: "7.4"
  mock:
    image: wiremock/wiremock:3.9.1
    ports: [8080]
    healthcheck: { http: /__admin/health }
    depends_on: [db]
services:
  api:
    command: [sleep, "1"]
    needs: [db, cache]
    ready: { tcp: true }
`

func loadGen(t *testing.T, body string) *File {
	t.Helper()
	p := filepath.Join(t.TempDir(), "envstack.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestGenerateCompose(t *testing.T) {
	f := loadGen(t, genStack)
	if !f.Generated() {
		t.Fatal("a stack with presets and no compose: should be generated")
	}
	a, err := f.GenerateCompose()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := f.GenerateCompose()
	if string(a) != string(b) {
		t.Fatal("GenerateCompose isn't stable")
	}
	for _, want := range []string{
		"image: postgres:16-alpine", "POSTGRES_DB: shop", "POSTGRES_PASSWORD: postgres", "pg_isready",
		"image: redis:7.4", "db-data:/var/lib/postgresql/data", "cache-data:/data",
		"image: wiremock/wiremock:3.9.1", "condition: service_healthy", "/__admin/health",
		"dev.envstack.generated", "# envstack-stack-sha256: ", "# envstack-body-sha256: ",
	} {
		if !strings.Contains(string(a), want) {
			t.Errorf("generated file lacks %q\n%s", want, a)
		}
	}
}

func TestWriteGeneratedStates(t *testing.T) {
	f := loadGen(t, genStack)
	steps := []GeneratedState{GeneratedMissing, GeneratedSame}
	for _, want := range steps {
		st, err := f.WriteGenerated()
		if err != nil || st != want {
			t.Fatalf("WriteGenerated = %v, %v; want %v", st, err, want)
		}
	}
	if err := f.UseGenerated(); err != nil || !f.FromGenerated() || f.Compose[0] != GeneratedFile {
		t.Fatalf("UseGenerated: %v, compose %v", err, f.Compose)
	}

	// A new stack file makes the old one stale; it is rewritten.
	g := loadGen(t, strings.Replace(genStack, `"7.4"`, `"7.2"`, 1))
	path := g.GeneratedPath()
	old, _ := os.ReadFile(f.GeneratedPath())
	if err := os.WriteFile(path, old, 0o644); err != nil {
		t.Fatal(err)
	}
	if st, err := g.WriteGenerated(); err != nil || st != GeneratedStale {
		t.Fatalf("stale: %v, %v", st, err)
	}

	// A hand edit is never written over.
	b, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(b, "# mine\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := g.WriteGenerated()
	var ee *EditedError
	if !errors.As(err, &ee) {
		t.Fatalf("an edited file should give EditedError, got %v", err)
	}
	if after, _ := os.ReadFile(path); !strings.HasSuffix(string(after), "# mine\n") {
		t.Fatal("the edit was lost")
	}
}

func TestEject(t *testing.T) {
	f := loadGen(t, genStack)
	if _, err := f.WriteGenerated(); err != nil {
		t.Fatal(err)
	}
	trimmed, err := f.Eject()
	if err != nil || len(trimmed) != 3 {
		t.Fatalf("Eject = %v, %v", trimmed, err)
	}
	g, err := Load(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if g.Generated() || len(g.Compose) != 1 || g.Compose[0] != GeneratedFile {
		t.Fatalf("after eject the stack should name %s, got %v", GeneratedFile, g.Compose)
	}
	body, _ := os.ReadFile(g.GeneratedPath())
	if strings.Contains(string(body), "envstack-body-sha256") || !strings.Contains(string(body), "postgres:16-alpine") {
		t.Fatalf("ejected compose file:\n%s", body)
	}
	if _, err := g.Eject(); err == nil {
		t.Fatal("ejecting twice should fail")
	}
}

func TestGeneratedChecks(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"version: 1\nname: x\ndependencies:\n  db: { preset: nope }\n", "preset"},
		{"version: 1\nname: x\ndependencies:\n  db: { image: postgres:16, version: \"16\" }\n", "version"},
		{"version: 1\nname: x\ndependencies:\n  db: { preset: postgres, depends_on: [ghost] }\n", "ghost"},
	} {
		p := filepath.Join(t.TempDir(), "envstack.yaml")
		os.WriteFile(p, []byte(c.body), 0o644)
		_, err := Load(p)
		if err == nil || !strings.Contains(err.Error()+problemsText(err), c.want) {
			t.Errorf("%q: want a problem naming %q, got %v", c.body, c.want, err)
		}
	}
}

func problemsText(err error) string {
	var se *Error
	if !errors.As(err, &se) {
		return ""
	}
	var b strings.Builder
	for _, p := range se.Problems {
		b.WriteString(p.Message + " " + p.Fix + " " + p.Path + "\n")
	}
	return b.String()
}

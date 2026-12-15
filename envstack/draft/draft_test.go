package draft

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

const repos = "../../examples/envstack-init/repos"

func has(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in:\n%s", w, s)
		}
	}
}

func gaps(r *Result) string {
	var b strings.Builder
	for _, g := range r.Couldnt {
		b.WriteString(g.What + "\n")
	}
	return b.String()
}

func TestDraftFromCompose(t *testing.T) {
	r, err := Draft(filepath.Join(repos, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "shop" || r.Generated || r.ComposeFile != "compose.yaml" {
		t.Fatalf("got %+v", r)
	}
	has(t, string(r.Stack),
		"compose: compose.yaml",
		"url: postgres://shop:shop@${host}:${port.5432}",
		"migrate:\n    wait: completed",
		"go: ./cmd/api",
		"needs: [cache, db]",
		`ADDR: "${host}:${port}"`,
		"DATABASE_URL: ${db.url}/shop?sslmode=disable",
		"LOG_LEVEL: ${env.LOG_LEVEL:-info}",
		"ready: { http: /healthz, timeout: 60s }",
		"pass: { env: CONFIG_FILE }",
		"db.url: postgres://shop:shop@${host}:${db.port.5432}/shop?sslmode=disable",
	)
	has(t, gaps(r), "cache has no healthcheck", "cmd/seed doesn't seem to listen", "search.addr to localhost:9200")
	if strings.Contains(string(r.Stack), "seed") {
		t.Error("a program that doesn't listen became a service")
	}
}

func TestDraftWithoutCompose(t *testing.T) {
	r, err := Draft(filepath.Join(repos, "notes"))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Generated || r.ComposeFile != "" {
		t.Fatalf("want a generated stack, got compose file %q", r.ComposeFile)
	}
	has(t, string(r.Stack), "preset: postgres", "POSTGRES_PASSWORD: app", "url: postgres://app:app@${host}:${port.5432}", "preset: redis")
	if strings.Contains(string(r.Stack), "compose:") {
		t.Errorf("a generated stack has no compose key:\n%s", r.Stack)
	}
	has(t, string(r.Stack), "DATABASE_URL: ${postgres.url}", "CACHE_URL: ${redis.url}", "PORT: ${port}", "ready: { http: /health,")
}

// The drafts load cleanly: written next to their compose file, the
// stack file reader finds nothing wrong.
func TestDraftsLoad(t *testing.T) {
	for _, repo := range []string{"shop", "notes"} {
		t.Run(repo, func(t *testing.T) {
			r, err := Draft(filepath.Join(repos, repo))
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(filepath.Join(repos, repo))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "envstack.yaml"), r.Stack, 0o644); err != nil {
				t.Fatal(err)
			}
			f, err := stackfile.Load(filepath.Join(dir, "envstack.yaml"))
			if err != nil {
				t.Fatalf("%v\n%s", err, r.Stack)
			}
			if r.Generated {
				// Envstack writes the compose file from the draft.
				c, err := f.GenerateCompose()
				if err != nil {
					t.Fatal(err)
				}
				has(t, string(c), "postgres:16-alpine", "pg_isready", "redis-cli", "POSTGRES_PASSWORD: app")
			}
		})
	}
}

func TestParsePort(t *testing.T) {
	for in, want := range map[any]port{
		5432:                  {container: 5432},
		"5432":                {container: 5432},
		"15432:5432":          {container: 5432, published: 15432},
		"127.0.0.1:2345:2345": {container: 2345, published: 2345},
		"8080/tcp":            {container: 8080},
		"nope":                {},
	} {
		if got := parsePort(in); got != want {
			t.Errorf("parsePort(%v) = %+v, want %+v", in, got, want)
		}
	}
	if got := parsePort(map[string]any{"target": 80, "published": "8081"}); got != (port{80, 8081}) {
		t.Errorf("long form: %+v", got)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"${db.url}":       "${db.url}",
		"${host}:${port}": `"${host}:${port}"`,
		"info":            "info",
		"true":            `"true"`,
		"8080":            `"8080"`,
		":8080":           `":8080"`,
		"two words":       `"two words"`,
	} {
		if got := q(in); got != want {
			t.Errorf("q(%q) = %s, want %s", in, got, want)
		}
	}
}

// Compose files as people write them: odd values, passwords with
// symbols or variables, ports left unpublished, labels as a list.
func TestDraftOddCompose(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/odd\n\ngo 1.25\n",
		"cmd/api/main.go": "package main\n\nimport (\n\t\"net/http\"\n\t\"os\"\n)\n\nfunc main() {\n\t_ = os.Getenv(\"METRICS_ADDR\")\n" +
			"\thttp.HandleFunc(\"/healthz\", nil)\n\t_ = http.ListenAndServe(os.Getenv(\"HTTP_ADDR\"), nil)\n}\n",
		"compose.yaml": `services:
  db:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: ${PG_PASSWORD:-secret}
    ports: ["5432"]
    healthcheck: { test: [CMD, pg_isready] }
  other:
    image: postgres:16
    environment: [POSTGRES_PASSWORD=p@ss/w:rd]
    ports: ["5432"]
    healthcheck: { test: [CMD, pg_isready] }
  cache:
    image: redis:7
    labels: ["team=shop"]
  api:
    build: .
    command: [/app/api]
    environment:
      HTTP_ADDR: ":8080"
      METRICS_ADDR: ":9090"
      AMP: "&foo"
      BRACE: "{x}"
      COLON: "abc:"
      HEX: 0x10
      RATIO: 1.50
      PASSTHROUGH:
      OTHER_URL: postgres://postgres:123456@other:5432/app
      CACHE_ADDR: cache:6379
`,
	}
	for n, b := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Draft(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "envstack.yaml"), r.Stack, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := stackfile.Load(filepath.Join(dir, "envstack.yaml"))
	if err != nil {
		t.Fatalf("%v\n%s", err, r.Stack)
	}
	env := f.Services["api"].Env
	for k, want := range map[string]string{
		"HTTP_ADDR": "${host}:${port}", "METRICS_ADDR": ":9090", "AMP": "&foo", "BRACE": "{x}", "COLON": "abc:",
		"HEX": "0x10", "RATIO": "1.50", "PASSTHROUGH": "${env.PASSTHROUGH:-}",
		"OTHER_URL": "postgres://postgres:123456@${host}:${other.port.5432}/app", "CACHE_ADDR": "cache:6379",
	} {
		if got := fmt.Sprint(env[k]); got != want {
			t.Errorf("env %s = %q, want %q", k, got, want)
		}
	}
	has(t, string(r.Stack),
		"url: postgres://postgres:${env.PG_PASSWORD:-secret}@${host}:${port.5432}",
		"url: postgres://postgres:p%40ss%2Fw%3Ard@${host}:${port.5432}",
	)
	has(t, gaps(r), "second address, METRICS_ADDR", "cache doesn't publish port 6379")
}

package stackfile

import (
	"os"
	"strings"
	"testing"
)

func TestComposeValue(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                 "plain",
		"${env.PG}":             "${PG}",
		"${env.PG:-dev}":        "${PG:-dev}",
		"pa$s":                  "pa$$s",
		"$${literal}":           "$${literal}",
		"x-${env.A}-${env.B:-}": "x-${A}-${B:-}",
	} {
		got, err := composeValue(in)
		if err != nil || got != want {
			t.Errorf("composeValue(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"${db.url}", "${host}", "${port.5432}"} {
		if _, err := composeValue(bad); err == nil {
			t.Errorf("composeValue(%q) should refuse", bad)
		}
	}
}

func TestGeneratedEnvRefsChecked(t *testing.T) {
	p := t.TempDir() + "/envstack.yaml"
	body := "version: 1\nname: x\ndependencies:\n  db:\n    preset: postgres\n    env: { A: \"${host}\" }\n"
	os.WriteFile(p, []byte(body), 0o644)
	_, err := Load(p)
	if err == nil || !strings.Contains(problemsText(err), "only ${env.NAME}") {
		t.Fatalf("want a problem about ${host}, got %v %s", err, problemsText(err))
	}
}

func TestNamedVolumesDeclared(t *testing.T) {
	f := loadGen(t, "version: 1\nname: x\ndependencies:\n  db:\n    preset: postgres\n    volumes: [\"pgconf:/etc/pg\", \"./init:/docker-entrypoint-initdb.d\"]\n")
	b, err := f.GenerateCompose()
	if err != nil {
		t.Fatal(err)
	}
	top := string(b[strings.LastIndex(string(b), "\nvolumes:"):])
	if !strings.Contains(top, "pgconf: {}") || strings.Contains(top, "./init") || !strings.Contains(top, "db-data: {}") {
		t.Fatalf("top-level volumes:\n%s", top)
	}
}

func TestTCPFallbackUsesBash(t *testing.T) {
	hc, err := healthcheck(&Check{TCP: true}, preset{}, []int{9000})
	if err != nil {
		t.Fatal(err)
	}
	if cmd := hc["test"].([]string)[1]; !strings.Contains(cmd, "bash -c 'exec 3<>/dev/tcp/localhost/9000'") {
		t.Fatalf("tcp check: %s", cmd)
	}
}

func TestEjectStaleFileUsesNewSettings(t *testing.T) {
	f := loadGen(t, genStack)
	if _, err := f.WriteGenerated(); err != nil {
		t.Fatal(err)
	}
	// The stack file moves on after the write; eject must keep the new tag.
	src, _ := os.ReadFile(f.Path)
	os.WriteFile(f.Path, []byte(strings.Replace(string(src), `"7.4"`, `"7.2"`, 1)), 0o644)
	g, err := Load(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Eject(); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(g.GeneratedPath())
	if !strings.Contains(string(body), "redis:7.2") {
		t.Fatalf("eject kept the stale file:\n%s", body)
	}
}

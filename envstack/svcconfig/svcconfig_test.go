package svcconfig

import (
	"strings"
	"testing"
)

const committed = `# console's local settings
http:
  addr: ":8081"
database:
  url: postgres://localhost:5432/console # local only
aerospike:
  enabled: true
  hosts: ["localhost:3000"]
log:
  level: debug
`

func TestRender(t *testing.T) {
	got, err := Render([]byte(committed), map[string]any{
		"http.addr":         ":40001",
		"database.url":      "postgres://127.0.0.1:40002/console",
		"aerospike.enabled": false,
		"services.billing":  map[string]any{"url": "http://127.0.0.1:40003"},
	}, "Written by envstack.")
	if err != nil {
		t.Fatal(err)
	}
	want := `# Written by envstack.

# console's local settings
http:
  addr: ":40001"
database:
  url: postgres://127.0.0.1:40002/console # local only
aerospike:
  enabled: false
  hosts: ["localhost:3000"]
log:
  level: debug
services:
  billing:
    url: http://127.0.0.1:40003
`
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	d := Diff("a", "b", []byte(committed), got)
	for _, l := range []string{"-  addr: \":8081\"", "+  addr: \":40001\"", "+  enabled: false", "+services:"} {
		if !strings.Contains(d, "\n"+l+"\n") {
			t.Errorf("diff lacks %q:\n%s", l, d)
		}
	}
	if Diff("a", "b", got, got) != "" {
		t.Error("diff of a file with itself isn't empty")
	}
}

func TestMissingAndDottedKeys(t *testing.T) {
	src := "cache:\n  enabled: true\nfeature.flags:\n  beta: false\n"
	miss, err := Missing([]byte(src), []string{"cache.enabled", "cache.addr", "feature.flags.beta"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(miss, ",") != "cache.addr" {
		t.Errorf("missing = %v", miss)
	}
	if _, err := Render([]byte("http: 1\n"), map[string]any{"http.addr": "x"}, ""); err == nil {
		t.Error("setting under a scalar should fail")
	}
}

func TestSupported(t *testing.T) {
	for p, want := range map[string]bool{"config/local.yaml": true, "a.YML": true, "a.json": false, ".env": false} {
		if Supported(p) != want {
			t.Errorf("Supported(%q) = %v", p, !want)
		}
	}
}

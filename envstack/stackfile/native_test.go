package stackfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandNative(t *testing.T) {
	t.Setenv("NATIVE_SET", "yes")
	v := NativeVars{
		Host:  "127.0.0.1",
		Ports: map[int]int{8000: 41000, 9000: 41001},
		Data:  "/d",
		Dir:   "/s",
		Deps:  map[string]map[int]int{"db": {5432: 42000}},
	}
	cases := map[string]string{
		"${host}:${port}":               "127.0.0.1:41000",
		"${port.9000}":                  "41001",
		"${data}/x ${dir}":              "/d/x /s",
		"${db.host}:${db.port}":         "127.0.0.1:42000",
		"${db.port.5432}":               "42000",
		"${env.NATIVE_SET}":             "yes",
		"${env.NATIVE_UNSET:-fallback}": "fallback",
	}
	for in, want := range cases {
		got, err := ExpandNative(in, v)
		if err != nil || got != want {
			t.Errorf("ExpandNative(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"${port.1234}", "${nope.port}", "${db.url}", "${env.NATIVE_UNSET}"} {
		if _, err := ExpandNative(bad, v); err == nil {
			t.Errorf("ExpandNative(%q) gave no error", bad)
		}
	}
}

func TestNativeBadRefIsCaughtAtLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("compose.yaml", "services:\n  files:\n    image: python:3.12-alpine\n    ports: [\"8000\"]\n")
	write("envstack.yaml", "version: 1\nname: x\ncompose: compose.yaml\ndependencies:\n  files:\n    native:\n      run: [python3, -m, http.server, \"${port.9999}\"]\n")
	_, err := Load(filepath.Join(dir, "envstack.yaml"))
	if err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("Load = %v, want an error naming port 9999", err)
	}
	write("envstack.yaml", "version: 1\nname: x\ncompose: compose.yaml\ndependencies:\n  files:\n    native:\n      run: [python3, -m, http.server, \"${port.8000}\"]\n")
	f, err := Load(filepath.Join(dir, "envstack.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if miss := f.NativeMissing([]string{"files"}); len(miss) != 0 {
		t.Fatalf("NativeMissing = %v, want none", miss)
	}
}

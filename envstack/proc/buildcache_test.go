package proc

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildCachedReusesAnUnchangedBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/svc\n\ngo 1.21\n")
	write("main.go", "package main\n\nfunc main() { println(1) }\n")
	out := filepath.Join(t.TempDir(), "svc")
	ctx := context.Background()

	steps := []struct {
		change string
		reused bool
	}{
		{"", false},   // first build
		{"", true},    // nothing changed
		{"2", false},  // the source changed
		{"2", true},   // unchanged again
		{"rm", false}, // the binary is gone
	}
	for i, s := range steps {
		switch s.change {
		case "2":
			if i == 2 {
				write("main.go", "package main\n\nfunc main() { println(2) }\n")
			}
		case "rm":
			os.Remove(out)
		}
		reused, msg, err := BuildCached(ctx, dir, ".", out)
		if err != nil {
			t.Fatalf("step %d: %v: %s", i, err, msg)
		}
		if reused != s.reused {
			t.Fatalf("step %d: reused = %v, want %v", i, reused, s.reused)
		}
	}
}

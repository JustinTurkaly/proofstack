package instance

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPrepareAndState(t *testing.T) {
	dir := t.TempDir()
	i := New(dir, "main")
	if err := i.Prepare(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{i.Path("logs"), i.Path("bin"), filepath.Join(dir, ".envstack", ".gitignore")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if i.Rel("logs", "a.log") != ".envstack/main/logs/a.log" {
		t.Fatalf("rel %s", i.Rel("logs", "a.log"))
	}
	if s, err := i.LoadState(); s != nil || err != nil {
		t.Fatalf("no state yet: %v %v", s, err)
	}
	want := &State{Stack: "demo", Instance: "main", Project: "demo-main", Compose: []string{"compose.yaml"}, Deps: []string{"postgres"},
		Services: []*ServiceState{{Name: "api", Pid: 42, Log: ".envstack/main/logs/api.log"}}}
	if err := i.SaveState(want); err != nil {
		t.Fatal(err)
	}
	got, err := i.LoadState()
	if err != nil || got.Project != "demo-main" || got.Service("api").Pid != 42 || got.Service("web") != nil {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := i.WriteFile("vars.env", []byte("token=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(i.Path("vars.env")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("vars.env: %v %v", fi.Mode(), err)
	}
	if err := i.Remove("vars.env"); err != nil {
		t.Fatal(err)
	}
	if err := i.Remove("vars.env"); err != nil {
		t.Fatal("removing a missing file is fine")
	}
	if err := i.ClearState(); err != nil {
		t.Fatal(err)
	}
	if err := i.ClearState(); err != nil {
		t.Fatal("clearing twice is fine")
	}
	if err := os.WriteFile(i.Path("state.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := i.LoadState(); err == nil {
		t.Fatal("a damaged state file should fail")
	}
}

func TestLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("advisory lock only")
	}
	i := New(t.TempDir(), "main")
	unlock, err := i.Lock(time.Second, "pid 1, envstack up")
	if err != nil {
		t.Fatal(err)
	}
	_, err = i.Lock(300*time.Millisecond, "pid 2, envstack down")
	var le *LockedError
	if !errors.As(err, &le) || le.Instance != "main" || le.Holder != "pid 1, envstack up" {
		t.Fatalf("second lock: %v", err)
	}
	unlock()
	unlock2, err := i.Lock(time.Second, "pid 3, envstack up")
	if err != nil {
		t.Fatal(err)
	}
	unlock2()
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	if names, err := List(dir); err != nil || len(names) != 0 {
		t.Fatalf("no instances: %v %v", names, err)
	}
	for _, n := range []string{"b", "a"} {
		if err := New(dir, n).SaveState(&State{Instance: n}); err != nil {
			t.Fatal(err)
		}
	}
	if err := New(dir, "empty").Prepare(); err != nil {
		t.Fatal(err)
	}
	names, err := List(dir)
	if err != nil || strings.Join(names, ",") != "a,b" {
		t.Fatalf("List = %v %v", names, err)
	}
}

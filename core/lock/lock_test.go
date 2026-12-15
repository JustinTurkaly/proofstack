package lock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reqs(file string) map[string]string {
	if !strings.HasSuffix(file, ".md") {
		return nil
	}
	b, _ := os.ReadFile(file)
	m := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if id, text, ok := strings.Cut(l, ": "); ok {
			m[id] = text
		}
	}
	return m
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStrictBlocksUntilApproved(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/spec.md", "REQ-1: one\nREQ-2: two\n")
	write(t, root, "a/ir/plan.json", "{}")
	l := New(Strict)
	if err := l.Approve(root, []string{"a"}, "Pat", time.Unix(0, 0), reqs); err != nil {
		t.Fatal(err)
	}
	r, _ := l.Check(root, "main", "", "", reqs)
	if len(r.Changes) != 0 || r.Blocked {
		t.Fatalf("unchanged: %+v", r)
	}
	write(t, root, "a/spec.md", "REQ-1: one\nREQ-2: two, changed\nREQ-3: three\n")
	os.Remove(filepath.Join(root, "a/ir/plan.json"))
	write(t, root, "b/spec.md", "REQ-9: nine\n")
	r, _ = l.Check(root, "main", "", "", reqs)
	if !r.Blocked || len(r.Changes) != 3 {
		t.Fatalf("got %+v", r)
	}
	c := r.Changes[1]
	if c.Path != "a/spec.md" || strings.Join(c.Changed, ",") != "REQ-2" || strings.Join(c.Added, ",") != "REQ-3" {
		t.Fatalf("spec change %+v", c)
	}
	if r.Changes[0].Change != "removed" || r.Changes[2].Change != "added" {
		t.Fatalf("got %+v", r.Changes)
	}
	r, _ = l.Check(root, "main", "", "Pat", reqs)
	if r.Blocked || r.ApprovedBy != "Pat" {
		t.Fatalf("approved: %+v", r)
	}
}

func TestOverrides(t *testing.T) {
	l := &Lock{Mode: Flexible, Overrides: []Override{{Branch: "release/*", Mode: Strict}, {Env: "production", Mode: Strict}}}
	for _, c := range []struct{ branch, env, want string }{
		{"feat/x", "", Flexible}, {"release/1.2", "", Strict}, {"feat/x", "production", Strict}, {"release", "", Flexible},
	} {
		if got := l.ModeFor(c.branch, c.env); got != c.want {
			t.Errorf("%s %s: got %s, want %s", c.branch, c.env, got, c.want)
		}
	}
}

func TestGlob(t *testing.T) {
	for _, c := range []struct {
		g, n string
		ok   bool
	}{{"**/spec.md", "spec.md", true}, {"**/spec.md", "a/b/spec.md", true}, {"**/ir/plan.json", "x/ir/plan.json", true}, {"**/ir/plan.json", "x/plan.json", false}} {
		if globMatch(c.g, c.n) != c.ok {
			t.Errorf("%s %s", c.g, c.n)
		}
	}
}

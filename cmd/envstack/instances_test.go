package main

import (
	"net"
	"testing"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

func TestWorktreeName(t *testing.T) {
	for _, c := range []struct{ base, want string }{
		{"proofstack", "proofstack"},
		{"My_Repo.feature", "my-repo-feature"},
		{"2024-work", "w-2024-work"},
		{"---", "w-"},
	} {
		if got := worktreeName(c.base, "/x/"+c.base); got != c.want {
			t.Errorf("worktreeName(%q) = %q, want %q", c.base, got, c.want)
		}
	}
	long := "a-very-long-worktree-folder-name-for-a-feature"
	a, b := worktreeName(long, "/one/"+long), worktreeName(long, "/two/"+long)
	if a == b || len(a) > 31 || !reInstance.MatchString(a) {
		t.Errorf("long names: %q and %q", a, b)
	}
}

func TestFreePortsReusesEachSlot(t *testing.T) {
	f := &stackfile.File{}
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	pick := freePorts(f, nil, nil)
	p1, _ := pick()
	p3, _ := pick()
	bp := busy.Addr().(*net.TCPAddr).Port
	next := freePorts(f, []int{p1, bp, p3}, nil)
	got := []int{}
	for i := 0; i < 3; i++ {
		p, err := next()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, p)
	}
	if got[0] != p1 || got[1] == bp || got[1] == p1 || got[1] == p3 || got[2] != p3 {
		t.Fatalf("got %v from prev %v", got, []int{p1, bp, p3})
	}
}

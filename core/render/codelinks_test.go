package render

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitHubWeb(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r.git":                "https://github.com/o/r",
		"https://x-access-token:abc@github.com/o/r": "https://github.com/o/r",
		"git@github.com:o/r.git":                    "https://github.com/o/r",
		"https://gitlab.com/o/r":                    "",
		"https://github.com.evil.example/o/r":       "",
	} {
		if got := githubWeb(in); got != want {
			t.Errorf("githubWeb(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRootGitHub(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return string(out)
	}
	run("init", "-q")
	run("commit", "-q", "--allow-empty", "-m", "x")
	run("remote", "add", "origin", "https://github.com/o/r.git")
	head := run("rev-parse", "HEAD")[:40]
	sub := filepath.Join(dir, "svc")
	if err := exec.Command("mkdir", sub).Run(); err != nil {
		t.Fatal(err)
	}
	if web, prefix := rootGitHub(sub, head); web != "https://github.com/o/r" || prefix != "svc/" {
		t.Errorf("rootGitHub = %q %q", web, prefix)
	}
	if web, _ := rootGitHub(sub, "0123456789abcdef0123456789abcdef01234567"); web != "" {
		t.Errorf("another commit linked to %q", web)
	}
	if web, _ := rootGitHub(filepath.Join(dir, "missing"), head); web != "" {
		t.Errorf("a missing root linked to %q", web)
	}
}

package render

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// rootGitHub is the https address of the GitHub repository a replay's
// module root is checked out from, and where the root sits in it, for links
// to a file at a commit. It is empty unless root is a git checkout of a
// GitHub repository whose HEAD is commit, so a link never points at another
// repository or another version of the file.
func rootGitHub(root, commit string) (web, prefix string) {
	if root == "" || len(commit) < 7 {
		return "", ""
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return "", ""
	}
	if head := git(root, "rev-parse", "HEAD"); head == "" || !strings.HasPrefix(head, commit) {
		return "", ""
	}
	if web = githubWeb(git(root, "config", "--get", "remote.origin.url")); web == "" {
		return "", ""
	}
	return web, git(root, "rev-parse", "--show-prefix")
}

var reGitHubRemote = regexp.MustCompile(`^(?:https://(?:[^@/]+@)?|ssh://git@|git@)github\.com[:/]([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// githubWeb turns a GitHub remote into its https address, without any
// user name or token the remote holds.
func githubWeb(remote string) string {
	m := reGitHubRemote.FindStringSubmatch(strings.TrimSpace(remote))
	if m == nil {
		return ""
	}
	return "https://github.com/" + m[1]
}

func git(dir string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

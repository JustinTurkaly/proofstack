package render

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// repoWeb is the https address of the GitHub repository a folder is in,
// for links to a file at a commit: from GitHub Actions' variables, or else
// the folder's origin remote. It is empty when neither names a GitHub repo.
func repoWeb(dir string) string {
	if srv, repo := os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY"); srv != "" && repo != "" {
		return githubWeb(srv + "/" + repo)
	}
	if dir == "" {
		return ""
	}
	return githubWeb(git(dir, "config", "--get", "remote.origin.url"))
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

// repoPrefix is where root sits in its git checkout, as "sub/dir/" or "",
// so a file relative to root can be linked from the repository's top.
func repoPrefix(root string) string {
	if root == "" {
		return ""
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return ""
	}
	return git(root, "rev-parse", "--show-prefix")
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

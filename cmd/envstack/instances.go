package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var reInstance = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// instanceName checks the --instance value and turns "auto" into a name
// taken from the git worktree that holds the stack file, so each
// checkout of a repo gets an instance of its own.
func instanceName(name, file string) (string, error) {
	if name == "auto" {
		dir, err := filepath.Abs(filepath.Dir(file))
		if err != nil {
			return "", err
		}
		out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
		if err != nil {
			return "", badInput("run envstack inside a git checkout, or name the instance with --instance NAME",
				"--instance auto names the instance after the git worktree, and %s isn't in one", rel(".", dir))
		}
		top := strings.TrimSpace(string(out))
		return worktreeName(filepath.Base(top), top), nil
	}
	if !reInstance.MatchString(name) {
		return "", badInput("use lower case letters, digits and -, starting with a letter, 31 at most, or auto",
			"instance %q isn't a usable name", name)
	}
	return name, nil
}

var reNotName = regexp.MustCompile(`[^a-z0-9]+`)

// worktreeName makes a usable instance name from a folder name. A name
// cut to fit ends in a short hash of the worktree's path, so two long
// names that start the same stay apart.
func worktreeName(base, path string) string {
	s := strings.Trim(reNotName.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "w-" + s
	}
	if len(s) > 31 {
		sum := sha256.Sum256([]byte(path))
		s = strings.TrimRight(s[:24], "-") + "-" + hex.EncodeToString(sum[:])[:6]
	}
	return s
}

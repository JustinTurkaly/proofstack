package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/lock"
)

func (a *app) lockCmd(args []string) error {
	if len(args) == 0 {
		return badInput("use proofstack lock approve or proofstack lock check", "give a lock subcommand")
	}
	switch args[0] {
	case "approve":
		return a.lockApprove(args[1:])
	case "check":
		return a.lockCheck(args[1:])
	}
	return badInput("use proofstack lock approve or proofstack lock check", "unknown lock subcommand %q", args[0])
}

// specReqs reads a spec's requirements, id to text, for the lock's
// per-requirement fingerprints. Anything that isn't a spec gives nil.
func specReqs(file string) map[string]string {
	ext := strings.ToLower(filepath.Ext(file))
	if ext != ".md" && ext != ".feature" {
		return nil
	}
	d, err := readSpec(file)
	if err != nil || d == nil {
		return nil
	}
	m := map[string]string{}
	for _, r := range d.Requirements {
		if r.ID != "" {
			m[r.ID] = r.Text
		}
	}
	return m
}

func (a *app) lockApprove(args []string) error {
	fs := newFlags("lock approve")
	file := fs.String("lock", lock.File, "the lock file")
	root := fs.String("root", ".", "the repo's root; paths are relative to it")
	by := fs.String("by", "", "the person approving (required)")
	mode := fs.String("mode", "", "set the repo's mode: flexible or strict (default: keep it, or flexible for a new lock)")
	paths, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return badInput("give the spec and plan files or folders a person approved", "nothing to approve")
	}
	if strings.TrimSpace(*by) == "" {
		return badInput("pass --by with the name of the person who approved them", "no approver given")
	}
	l := lock.New(*mode)
	if b, err := os.ReadFile(*file); err == nil {
		if l, err = lock.Read(b); err != nil {
			return badInput("fix the lock file, or remove it to start over", "%s: %v", *file, err)
		}
		if *mode != "" {
			l.Mode = *mode
		}
	}
	if _, err := lock.Read([]byte(fmt.Sprintf(`{"schema":%q,"mode":%q}`, lock.Schema, l.Mode))); err != nil {
		return badInput("use --mode flexible or --mode strict", "%v", err)
	}
	if err := l.Approve(*root, paths, *by, time.Now(), specReqs); err != nil {
		return err
	}
	if err := writeJSON(*file, l); err != nil {
		return err
	}
	return a.result(l, func(w io.Writer) {
		fmt.Fprintf(w, "approved by %s in %s (%s mode, %s)\n", *by, *file, l.Mode, plural(len(l.Approved), "file"))
	})
}

func (a *app) lockCheck(args []string) error {
	fs := newFlags("lock check")
	file := fs.String("lock", lock.File, "the lock file")
	root := fs.String("root", ".", "the repo's root")
	base := fs.String("base", "", "read the lock file as it is on this git ref (such as origin/main), so a PR can't approve its own changes")
	branch := fs.String("branch", "", "the branch the PR merges into, for the lock's overrides (default: the current git branch)")
	env := fs.String("env", os.Getenv("PROOFSTACK_ENV"), "the environment, for the lock's overrides (default $PROOFSTACK_ENV)")
	approvedBy := fs.String("approved-by", "", "the person who approved this PR's spec and plan changes, such as from an approving review")
	md := fs.String("markdown", "", "also write the PR comment's section to this file")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("pass the repo with --root", "lock check takes no arguments, got %d", len(pos))
	}
	var b []byte
	if *base != "" {
		cmd := exec.Command("git", "show", *base+":"+filepath.ToSlash(*file))
		cmd.Dir = *root
		if b, err = cmd.Output(); err != nil {
			return badInput("fetch the base branch first, or check without --base", "no %s on %s", *file, *base)
		}
	} else if b, err = os.ReadFile(filepath.Join(*root, *file)); err != nil {
		return badInput("approve the specs and plans first with proofstack lock approve", "no lock file: %v", err)
	}
	l, err := lock.Read(b)
	if err != nil {
		return badInput("fix the lock file", "%s: %v", *file, err)
	}
	if *branch == "" {
		cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
		cmd.Dir = *root
		if out, err := cmd.Output(); err == nil {
			*branch = strings.TrimSpace(string(out))
		}
	}
	res, err := l.Check(*root, *branch, *env, *approvedBy, specReqs)
	if err != nil {
		return err
	}
	if *base != "" {
		// Only the base's lock counts, so a change to the lock file itself
		// (its mode, overrides or fingerprints) is a change to approve too.
		head, err := os.ReadFile(filepath.Join(*root, *file))
		switch {
		case os.IsNotExist(err):
			res.Add(lock.Change{Path: filepath.ToSlash(*file), Change: "removed"})
		case err != nil:
			return err
		case !bytes.Equal(head, b):
			res.Add(lock.Change{Path: filepath.ToSlash(*file), Change: "changed"})
		}
	}
	if *md != "" {
		if err := os.WriteFile(*md, []byte(lock.Markdown(res)), 0o644); err != nil {
			return err
		}
	}
	err = a.result(res, func(w io.Writer) { io.WriteString(w, lock.Markdown(res)) })
	if err == nil && res.Blocked {
		return done(1)
	}
	return err
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

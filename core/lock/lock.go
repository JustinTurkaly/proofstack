// Package lock says how far an agent may change approved specs and plans
// (HONEY-239).
//
// A repo keeps proofstack.lock.json: a mode and the fingerprints of the
// spec and plan files a person approved. In flexible mode an agent may
// change them, and every change is listed for the PR comment. In strict
// mode a PR that adds, changes or removes them fails the check until a
// person approves the change.
package lock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Schema names the lock file format.
const Schema = "proofstack.lock/v1"

// File is the lock file's usual name, at the repo's root.
const File = "proofstack.lock.json"

// Modes.
const (
	Flexible = "flexible"
	Strict   = "strict"
)

// DefaultWatch is where specs and plans usually live. A file that matches
// and isn't approved counts as added.
var DefaultWatch = []string{"**/spec.md", "**/*.feature", "**/ir/plan.json", "**/proofstack.plan.json"}

// Lock is the lock file.
type Lock struct {
	Schema string `json:"schema"`
	// Mode is the repo's mode: flexible (the default) or strict.
	Mode string `json:"mode"`
	// Overrides set another mode for some branches or environments. The
	// last one that matches wins.
	Overrides []Override `json:"overrides,omitempty"`
	// Watch are the globs of spec and plan files, relative to the repo's
	// root. ** matches any number of folders. Default: DefaultWatch.
	Watch    []string `json:"watch,omitempty"`
	Approved []Entry  `json:"approved"`
}

// Override sets Mode for a branch glob, an environment, or both.
type Override struct {
	Branch string `json:"branch,omitempty"`
	Env    string `json:"env,omitempty"`
	Mode   string `json:"mode"`
}

// Entry is one approved file.
type Entry struct {
	Path       string    `json:"path"`
	SHA256     string    `json:"sha256"`
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
	// Requirements fingerprints each requirement of a spec, by id, so a
	// change can name the requirements it touched.
	Requirements map[string]string `json:"requirements,omitempty"`
}

// Reqs reads a spec's requirements as id to text. It returns nil for a
// file that isn't a spec.
type Reqs func(file string) map[string]string

// Change is one way a PR moved an approved spec or plan.
type Change struct {
	Path   string `json:"path"`
	Change string `json:"change"` // added, changed or removed
	// The requirements it added, changed or removed, when the file is a spec.
	Added   []string `json:"requirements_added,omitempty"`
	Changed []string `json:"requirements_changed,omitempty"`
	Removed []string `json:"requirements_removed,omitempty"`
}

// Result is what check found.
type Result struct {
	Mode       string   `json:"mode"`
	Branch     string   `json:"branch,omitempty"`
	Env        string   `json:"env,omitempty"`
	Changes    []Change `json:"changes"`
	ApprovedBy string   `json:"approved_by,omitempty"`
	// Blocked is true in strict mode when there are changes and no person
	// approved them.
	Blocked bool `json:"blocked"`
}

// Read reads a lock file.
func Read(b []byte) (*Lock, error) {
	var l Lock
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	if l.Schema != Schema {
		return nil, fmt.Errorf("schema is %q, not %q", l.Schema, Schema)
	}
	if err := checkMode(l.Mode, true); err != nil {
		return nil, err
	}
	for _, o := range l.Overrides {
		if err := checkMode(o.Mode, false); err != nil {
			return nil, fmt.Errorf("an override: %v", err)
		}
		if o.Branch == "" && o.Env == "" {
			return nil, fmt.Errorf("an override names neither a branch nor an env")
		}
	}
	return &l, nil
}

func checkMode(m string, emptyOK bool) error {
	if m == Flexible || m == Strict || (emptyOK && m == "") {
		return nil
	}
	return fmt.Errorf("mode is %q: use flexible or strict", m)
}

// New is an empty lock in mode.
func New(mode string) *Lock {
	if mode == "" {
		mode = Flexible
	}
	return &Lock{Schema: Schema, Mode: mode, Approved: []Entry{}}
}

// ModeFor is the mode for a branch and environment.
func (l *Lock) ModeFor(branch, env string) string {
	mode := l.Mode
	if mode == "" {
		mode = Flexible
	}
	for _, o := range l.Overrides {
		if o.Branch != "" && !globMatch(o.Branch, branch) {
			continue
		}
		if o.Env != "" && o.Env != env {
			continue
		}
		mode = o.Mode
	}
	return mode
}

// Approve fingerprints files, given relative to root, as approved by a
// person. A folder approves every file in it.
func (l *Lock) Approve(root string, paths []string, by string, now time.Time, reqs Reqs) error {
	if strings.TrimSpace(by) == "" {
		return fmt.Errorf("no approver given")
	}
	var files []string
	for _, p := range paths {
		rel := filepath.ToSlash(filepath.Clean(p))
		full := filepath.Join(root, rel)
		info, err := os.Stat(full)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			files = append(files, rel)
			continue
		}
		err = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == ".proofstack" {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				r, _ := filepath.Rel(root, p)
				files = append(files, filepath.ToSlash(r))
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, f := range files {
		sum, err := hashFile(filepath.Join(root, f))
		if err != nil {
			return err
		}
		e := Entry{Path: f, SHA256: sum, ApprovedBy: by, ApprovedAt: now.UTC(), Requirements: hashReqs(reqs, filepath.Join(root, f))}
		replaced := false
		for i := range l.Approved {
			if l.Approved[i].Path == f {
				l.Approved[i], replaced = e, true
			}
		}
		if !replaced {
			l.Approved = append(l.Approved, e)
		}
	}
	sort.Slice(l.Approved, func(i, j int) bool { return l.Approved[i].Path < l.Approved[j].Path })
	return nil
}

// Check compares the files under root with the lock. approvedBy names the
// person who approved this PR's changes, if one did.
func (l *Lock) Check(root, branch, env, approvedBy string, reqs Reqs) (*Result, error) {
	r := &Result{Mode: l.ModeFor(branch, env), Branch: branch, Env: env, Changes: []Change{}}
	known := map[string]bool{}
	for _, e := range l.Approved {
		known[e.Path] = true
		full := filepath.Join(root, filepath.FromSlash(e.Path))
		sum, err := hashFile(full)
		if os.IsNotExist(err) {
			c := Change{Path: e.Path, Change: "removed"}
			for id := range e.Requirements {
				c.Removed = append(c.Removed, id)
			}
			sort.Strings(c.Removed)
			r.Changes = append(r.Changes, c)
			continue
		}
		if err != nil {
			return nil, err
		}
		if sum == e.SHA256 {
			continue
		}
		c := Change{Path: e.Path, Change: "changed"}
		now := hashReqs(reqs, full)
		for id, h := range now {
			old, ok := e.Requirements[id]
			switch {
			case !ok:
				c.Added = append(c.Added, id)
			case old != h:
				c.Changed = append(c.Changed, id)
			}
		}
		for id := range e.Requirements {
			if _, ok := now[id]; !ok {
				c.Removed = append(c.Removed, id)
			}
		}
		sort.Strings(c.Added)
		sort.Strings(c.Changed)
		sort.Strings(c.Removed)
		r.Changes = append(r.Changes, c)
	}
	watch := l.Watch
	if len(watch) == 0 {
		watch = DefaultWatch
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); p != root && (n == ".git" || n == ".proofstack" || n == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if known[rel] {
			return nil
		}
		for _, w := range watch {
			if globMatch(w, rel) {
				c := Change{Path: rel, Change: "added"}
				for id := range hashReqs(reqs, p) {
					c.Added = append(c.Added, id)
				}
				sort.Strings(c.Added)
				r.Changes = append(r.Changes, c)
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(r.Changes, func(i, j int) bool { return r.Changes[i].Path < r.Changes[j].Path })
	r.ApprovedBy = strings.TrimSpace(approvedBy)
	r.Blocked = r.Mode == Strict && len(r.Changes) > 0 && r.ApprovedBy == ""
	return r, nil
}

// Add records another change, such as to the lock file itself, and
// updates Blocked.
func (r *Result) Add(c Change) {
	r.Changes = append(r.Changes, c)
	sort.SliceStable(r.Changes, func(i, j int) bool { return r.Changes[i].Path < r.Changes[j].Path })
	r.Blocked = r.Mode == Strict && r.ApprovedBy == ""
}

// Markdown is the PR comment's section on spec and plan changes.
func Markdown(r *Result) string {
	var b strings.Builder
	switch {
	case len(r.Changes) == 0:
		fmt.Fprintf(&b, "**Approved specs and plans** (%s mode): no changes.\n", r.Mode)
		return b.String()
	case r.Blocked:
		fmt.Fprintf(&b, "**Strict mode: this PR changes approved specs or plans without a new approval.** The Proofstack check fails until a person approves these changes:\n\n")
	case r.Mode == Strict:
		fmt.Fprintf(&b, "**Approved specs and plans** (strict mode): %s approved these changes.\n\n", r.ApprovedBy)
	default:
		fmt.Fprintf(&b, "**Approved specs and plans** (flexible mode): this PR changes them. Review what moved:\n\n")
	}
	for _, c := range r.Changes {
		fmt.Fprintf(&b, "- `%s` %s", c.Path, c.Change)
		var parts []string
		if len(c.Added) > 0 {
			parts = append(parts, "adds "+strings.Join(c.Added, ", "))
		}
		if len(c.Changed) > 0 {
			parts = append(parts, "changes "+strings.Join(c.Changed, ", "))
		}
		if len(c.Removed) > 0 {
			parts = append(parts, "removes "+strings.Join(c.Removed, ", "))
		}
		if len(parts) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(parts, "; "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func hashFile(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}

func hashReqs(reqs Reqs, file string) map[string]string {
	if reqs == nil {
		return nil
	}
	m := reqs(file)
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for id, text := range m {
		s := sha256.Sum256([]byte(text))
		out[id] = hex.EncodeToString(s[:8])
	}
	return out
}

// globMatch matches a slash-separated name against a glob in which **
// stands for any number of folders.
func globMatch(glob, name string) bool {
	return matchParts(strings.Split(glob, "/"), strings.Split(name, "/"))
}

func matchParts(g, n []string) bool {
	for len(g) > 0 {
		if g[0] == "**" {
			for i := 0; i <= len(n); i++ {
				if matchParts(g[1:], n[i:]) {
					return true
				}
			}
			return false
		}
		if len(n) == 0 {
			return false
		}
		if ok, _ := path.Match(g[0], n[0]); !ok {
			return false
		}
		g, n = g[1:], n[1:]
	}
	return len(n) == 0
}

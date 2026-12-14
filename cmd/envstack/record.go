package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/compose"
	"github.com/JustinTurkaly/proofstack/envstack/dataset"
	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// envRecord is what a run needs to say what it ran against: the stack,
// the exact images, the services' commit and the data's seed and source.
type envRecord struct {
	Stack string `json:"stack"`
	// Commit is the git commit of the repo the services are built from,
	// and Dirty says it had changes that aren't committed.
	Commit string `json:"commit,omitempty"`
	Dirty  bool   `json:"dirty,omitempty"`
	// Images are the dependencies' images, by part.
	Images []imageRef `json:"images,omitempty"`
	// Seed is the seed the dataset was made with, when one is loaded.
	Seed *uint64 `json:"seed,omitempty"`
	// DataHash is a sha256 of every factory and dataset file, so two runs
	// can tell whether they made data from the same definitions.
	DataHash string `json:"data_hash,omitempty"`
}

// imageRef is one dependency's image: its name and its id.
type imageRef struct {
	Part  string `json:"part"`
	Image string `json:"image,omitempty"`
	ID    string `json:"id,omitempty"`
}

// record works out the envRecord for an instance that is up. What it
// can't find out (no git, no Docker) it leaves out.
func record(f *stackfile.File, inst *instance.Instance, project *compose.Project) *envRecord {
	r := &envRecord{Stack: f.Name}
	r.Commit, r.Dirty = gitCommit(f.Dir)
	if project != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if ps, err := project.Ps(ctx); err == nil {
			ids, _ := project.ImageIDs(ctx, ps)
			for name, c := range ps {
				r.Images = append(r.Images, imageRef{Part: name, Image: c.Image, ID: ids[name]})
			}
			sort.Slice(r.Images, func(i, j int) bool { return r.Images[i].Part < r.Images[j].Part })
		}
	}
	if b, err := os.ReadFile(inst.Path(datasetFile)); err == nil {
		var l loaded
		if json.Unmarshal(b, &l) == nil && l.Dataset != "" {
			seed := l.Seed
			r.Seed = &seed
		}
	}
	r.DataHash = dataHash(f.Dir)
	return r
}

// gitCommit is the HEAD commit of the repo at dir, and whether its
// working tree has changes. Both are empty outside a git repo.
func gitCommit(dir string) (string, bool) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", false
	}
	st, _ := exec.Command("git", "-C", dir, "status", "--porcelain", "--untracked-files=no").Output()
	return strings.TrimSpace(string(out)), len(strings.TrimSpace(string(st))) > 0
}

// dataHash hashes the factory and dataset files under dir, by name and
// content, in name order. It is "" when there are none.
func dataHash(dir string) string {
	var files []string
	for _, sub := range []string{factory.Dir, dataset.Dir} {
		for _, pat := range []string{"*.yaml", "*.yml"} {
			m, _ := filepath.Glob(filepath.Join(dir, sub, pat))
			files = append(files, m...)
		}
	}
	if len(files) == 0 {
		return ""
	}
	sort.Strings(files)
	h := sha256.New()
	for _, path := range files {
		rel, _ := filepath.Rel(dir, path)
		io.WriteString(h, filepath.ToSlash(rel)+"\n")
		if b, err := os.ReadFile(path); err == nil {
			h.Write(b)
		}
		io.WriteString(h, "\n")
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

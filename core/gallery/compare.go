package gallery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
)

// Adapter is the program that compares two pictures and draws what differs:
// the Playwright adapter, with Playwright's own picture check.
const Adapter = "proofstack-playwright"

// ErrNoAdapter says the adapter isn't installed.
var ErrNoAdapter = backend.MissingTool("comparing pictures needs the Playwright adapter: proofstack-playwright is not on PATH (see adapters/playwright/README.md)")

type pair struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Diff   string `json:"diff"`
}

type compared struct {
	Same   bool   `json:"same"`
	Pixels int    `json:"pixels"`
	Note   string `json:"note"`
	Diff   bool   `json:"diff"`
}

// Compare holds g against the older pictures in before, matched by file.
// The pictures of what differs go in diffs. A threshold above 0, up to 1,
// lets a pixel's color move that far before it counts.
func (g *Gallery) Compare(ctx context.Context, before, diffs string, threshold float64) error {
	old, err := Read(before)
	if err != nil {
		return err
	}
	g.Compared = true
	olds := map[string]*Picture{}
	for _, p := range old.Pictures {
		olds[p.File] = p
	}
	var asked []*Picture
	var pairs []pair
	for _, p := range g.Pictures {
		was := olds[p.File]
		delete(olds, p.File)
		if was == nil {
			p.Status = New
			continue
		}
		same, err := samePixels(was.after, p.after)
		if err != nil {
			return err
		}
		if same {
			p.Status = Same
			continue
		}
		p.before = was.after
		asked = append(asked, p)
		one := pair{Diff: filepath.Join(diffs, fmt.Sprintf("%d.png", len(pairs)))}
		if one.Before, err = filepath.Abs(p.before); err != nil {
			return err
		}
		if one.After, err = filepath.Abs(p.after); err != nil {
			return err
		}
		if one.Diff, err = filepath.Abs(one.Diff); err != nil {
			return err
		}
		pairs = append(pairs, one)
	}
	for _, p := range old.Pictures {
		if olds[p.File] == nil {
			continue
		}
		p.Status, p.before, p.after = Gone, p.after, ""
		g.Pictures = append(g.Pictures, p)
	}
	if len(pairs) == 0 {
		return nil
	}
	results, err := ask(ctx, pairs, threshold)
	if err != nil {
		return err
	}
	for i, r := range results {
		p := asked[i]
		if r.Same && threshold > 0 {
			p.Status, p.before = Same, ""
			continue
		}
		p.Status, p.Pixels = Changed, r.Pixels
		switch {
		case r.Same:
			// Playwright leaves out pixels that only smooth an edge, and
			// colors nearer than 8 bits. The pictures still aren't the
			// same, so say so.
			p.Change = "too little to mark"
		case r.Note != "":
			p.Change = r.Note
		case r.Pixels == 1:
			p.Change = "1 pixel"
		default:
			p.Change = fmt.Sprintf("%d pixels", r.Pixels)
		}
		if r.Diff {
			p.Diff = pairs[i].Diff
		}
	}
	return nil
}

func ask(ctx context.Context, pairs []pair, threshold float64) ([]compared, error) {
	path, err := exec.LookPath(Adapter)
	if err != nil {
		return nil, ErrNoAdapter
	}
	in, err := json.Marshal(map[string]any{"pairs": pairs, "threshold": threshold})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "compare")
	cmd.Stdin = bytes.NewReader(in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 3 {
			return nil, backend.MissingTool("comparing pictures: " + msg)
		}
		return nil, fmt.Errorf("%s compare failed: %v: %s", Adapter, err, msg)
	}
	var out struct {
		Results []compared `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return nil, fmt.Errorf("%s compare wrote no results: %v", Adapter, err)
	}
	if len(out.Results) != len(pairs) {
		return nil, fmt.Errorf("%s compare answered for %d of %d pictures", Adapter, len(out.Results), len(pairs))
	}
	return out.Results, nil
}

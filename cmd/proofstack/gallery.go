package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/gallery"
)

// gallery puts a folder of pictures on one page, and with --before shows
// what changed since an older folder.
func (a *app) gallery(args []string) error {
	fs := newFlags("gallery")
	before := fs.String("before", "", "older folder of the same pictures to compare with")
	out := fs.String("o", "gallery", "folder to write the page to; a gallery that is there is replaced")
	title := fs.String("title", "", "the page's title (default: the one in "+gallery.ListFile+", else the folder's name)")
	threshold := fs.Float64("threshold", 0, "how far a pixel's color may move before it counts, from 0 to 1")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("give the folder that holds the PNG pictures", "give exactly one folder of pictures")
	}
	if *threshold < 0 || *threshold > 1 {
		return badInput("use a number from 0 to 1", "--threshold is %v", *threshold)
	}
	for _, from := range []string{pos[0], *before} {
		if from != "" && overlaps(from, *out) {
			return badInput("write the page to another folder with -o", "%s and %s hold each other", *out, from)
		}
	}
	g, err := gallery.Read(pos[0])
	if err != nil {
		return badPictures(err)
	}
	if len(g.Pictures) == 0 {
		return badInput("give the folder that holds the PNG pictures", "no PNG pictures in %s", pos[0])
	}
	if *title != "" {
		g.Title = *title
	}
	if g.Title == "" {
		abs, err := filepath.Abs(pos[0])
		if err != nil {
			return err
		}
		g.Title = filepath.Base(abs)
	}
	if *before != "" {
		diffs, err := os.MkdirTemp("", "proofstack-diffs-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(diffs)
		if err := g.Compare(context.Background(), *before, diffs, *threshold); err != nil {
			return badPictures(err)
		}
	}
	if err := g.Write(*out); err != nil {
		return badPictures(err)
	}
	page := filepath.Join(*out, "index.html")
	counts := map[string]int{"pictures": len(g.Pictures)}
	var moved []*gallery.Picture
	if g.Compared {
		for _, s := range []string{gallery.Same, gallery.Changed, gallery.New, gallery.Gone} {
			counts[s] = g.Count(s)
		}
		for _, p := range g.Pictures {
			if p.Moved() {
				moved = append(moved, p)
			}
		}
	}
	doc := map[string]any{"page": page, "title": g.Title, "counts": counts}
	if g.Compared {
		doc["moved"] = append([]*gallery.Picture{}, moved...)
	}
	return a.result(doc, func(w io.Writer) {
		fmt.Fprintf(w, "%d pictures in %s\n", len(g.Pictures), page)
		if !g.Compared {
			return
		}
		if len(moved) == 0 {
			fmt.Fprintln(w, "none changed")
			return
		}
		fmt.Fprintf(w, "%d changed, %d new, %d gone\n", counts[gallery.Changed], counts[gallery.New], counts[gallery.Gone])
		for _, p := range moved {
			fmt.Fprintf(w, "  %s: %s\n", p.File, strings.TrimSuffix(p.Status+", "+p.Change, ", "))
		}
	})
}

func badPictures(err error) error {
	switch {
	case errors.Is(err, gallery.ErrBadList):
		return badInput("fix the picture or "+gallery.ListFile+"; proofstack gallery --help says what it reads", "%v", err)
	case errors.Is(err, gallery.ErrNotOurs):
		return badInput("name a new or empty folder with -o", "%v", err)
	}
	return err
}

// overlaps says whether one folder is the other, or inside it.
func overlaps(a, b string) bool {
	x, errX := filepath.Abs(a)
	y, errY := filepath.Abs(b)
	if errX != nil || errY != nil {
		return false
	}
	inside := func(in, of string) bool {
		rel, err := filepath.Rel(of, in)
		return err == nil && (rel == "." || filepath.IsLocal(rel))
	}
	return inside(x, y) || inside(y, x)
}

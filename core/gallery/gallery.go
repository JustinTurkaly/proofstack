// Package gallery puts a folder of pictures on one page, grouped by screen,
// and shows what changed since an older folder of the same pictures.
package gallery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ListFile may sit in the folder of pictures to name, group and order them.
const ListFile = "pictures.json"

// How a picture compares with the older one.
const (
	Same    = "same"
	Changed = "changed"
	New     = "new"
	Gone    = "gone"
)

// Picture is one picture on the page.
type Picture struct {
	ID     string            `json:"id"`
	File   string            `json:"file"` // inside the folder, with forward slashes
	Group  string            `json:"group"`
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"` // such as Size: Phone
	Note   string            `json:"note,omitempty"`
	Width  int               `json:"width"`
	Height int               `json:"height"`
	// Status is empty when there was nothing to compare with.
	Status string `json:"status,omitempty"`
	Pixels int    `json:"pixels,omitempty"` // how many differ, when it could be counted
	Change string `json:"change,omitempty"` // what changed, in words
	// Where the pictures are on the page, relative to it.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Diff   string `json:"diff,omitempty"`

	before, after string // the files they were read from
}

// Gallery is a page of pictures.
type Gallery struct {
	Schema   string     `json:"schema"`
	Title    string     `json:"title"`
	Compared bool       `json:"compared"`
	Pictures []*Picture `json:"pictures"`
}

// Count says how many pictures have a status.
func (g *Gallery) Count(status string) int {
	n := 0
	for _, p := range g.Pictures {
		if p.Status == status {
			n++
		}
	}
	return n
}

// ErrBadList is a pictures.json, or a picture, that can't be used.
var ErrBadList = errors.New("can't use the pictures")

func badList(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadList, fmt.Sprintf(format, args...))
}

// list is pictures.json.
type list struct {
	Title    string    `json:"title"`
	Pictures []Picture `json:"pictures"`
}

// Read finds the PNG pictures in dir and its folders. With a pictures.json
// they come in its order and by its names, then any it leaves out. Without
// one, a picture's group is its folder and its name is its file's.
func Read(dir string) (*Gallery, error) {
	files, err := pictures(dir)
	if err != nil {
		return nil, err
	}
	g := &Gallery{}
	listed, err := readList(filepath.Join(dir, ListFile))
	if err != nil {
		return nil, err
	}
	g.Title = listed.Title
	seen := map[string]bool{}
	for i := range listed.Pictures {
		p := listed.Pictures[i]
		if !files[p.File] {
			return nil, badList("%s names %q, which isn't a PNG in %s", ListFile, p.File, dir)
		}
		if seen[p.File] {
			return nil, badList("%s names %q twice", ListFile, p.File)
		}
		seen[p.File] = true
		g.Pictures = append(g.Pictures, &Picture{File: p.File, Group: p.Group, Name: p.Name, Labels: p.Labels, Note: p.Note})
	}
	var rest []string
	for f := range files {
		if !seen[f] {
			rest = append(rest, f)
		}
	}
	sort.Strings(rest)
	for _, f := range rest {
		g.Pictures = append(g.Pictures, &Picture{File: f})
	}
	for _, p := range g.Pictures {
		p.after = filepath.Join(dir, filepath.FromSlash(p.File))
		if err := p.complete(p.after); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// pictures lists dir's PNG files. Links are left out, so a page never
// copies a file from somewhere else.
func pictures(dir string) (map[string]bool, error) {
	files := map[string]bool{}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != dir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(path), ".png") {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	return files, err
}

func readList(path string) (*list, error) {
	l := &list{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, badList("%s: %v", path, err)
	}
	return l, nil
}

// complete fills in what the list left out, and the picture's size.
func (p *Picture) complete(path string) error {
	if p.Group == "" {
		p.Group = words(filepath.Base(filepath.Dir(filepath.FromSlash(p.File))))
		if !strings.Contains(p.File, "/") {
			p.Group = "Pictures"
		}
	}
	if p.Name == "" {
		base := filepath.Base(filepath.FromSlash(p.File))
		p.Name = words(strings.TrimSuffix(base, filepath.Ext(base)))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		return badList("%s isn't a PNG picture: %v", path, err)
	}
	if !ends(f) {
		return badList("%s is cut off", path)
	}
	p.Width, p.Height = c.Width, c.Height
	return nil
}

// ends says whether a PNG file has its last chunk, without decoding it all.
func ends(f *os.File) bool {
	const last = "\x00\x00\x00\x00IEND\xaeB\x60\x82"
	b := make([]byte, 1024)
	i, err := f.Stat()
	if err != nil {
		return false
	}
	n, err := f.ReadAt(b, max(0, i.Size()-int64(len(b))))
	return (err == nil || errors.Is(err, io.EOF)) && bytes.Contains(b[:n], []byte(last))
}

// words turns a file name into words: empty-cart is Empty cart.
func words(name string) string {
	s := strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(name))
	if s == "" {
		return name
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var reNotSlug = regexp.MustCompile(`[^a-z0-9]+`)

// name gives each picture an id for links to it. None is one of the page's own.
func (g *Gallery) name() {
	taken := map[string]bool{}
	for _, p := range g.Pictures {
		base := strings.Trim(reNotSlug.ReplaceAllString(strings.ToLower(strings.TrimSuffix(p.File, filepath.Ext(p.File))), "-"), "-")
		base = strings.TrimSuffix("shot-"+base, "-")
		p.ID = base
		for n := 2; taken[p.ID]; n++ {
			p.ID = base + "-" + strconv.Itoa(n)
		}
		taken[p.ID] = true
	}
}

// samePixels says whether two PNG files show exactly the same picture.
func samePixels(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	if bytes.Equal(x, y) {
		return true, nil
	}
	p, err := png.Decode(bytes.NewReader(x))
	if err != nil {
		return false, badList("%s isn't a PNG picture: %v", a, err)
	}
	q, err := png.Decode(bytes.NewReader(y))
	if err != nil {
		return false, badList("%s isn't a PNG picture: %v", b, err)
	}
	return sameImage(p, q), nil
}

func sameImage(p, q image.Image) bool {
	if p.Bounds() != q.Bounds() {
		return false
	}
	r := p.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, a1 := p.At(x, y).RGBA()
			r2, g2, b2, a2 := q.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}

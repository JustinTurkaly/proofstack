package gallery

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed gallery.html
var pageHTML string

var pageTmpl = template.Must(template.New("gallery").Parse(pageHTML))

// RecordFile is the page's list of pictures. With Schema in it, it marks a
// folder as one that Write made, and may replace.
const RecordFile = "gallery.json"

// Schema marks a gallery.json as one that Write made.
const Schema = "proofstack.gallery/v1"

// ErrNotOurs says the folder to write to holds something else.
var ErrNotOurs = errors.New("the folder isn't empty and isn't a gallery")

type groupView struct {
	Name     string
	ID       string
	Pictures []*Picture
	Changed  int
}

type filterView struct {
	Name   string
	Values []string
}

type pageView struct {
	*Gallery
	Groups                   []*groupView
	Filters                  []*filterView
	Changed, New, Gone, Same int
	Moved                    int
}

// Moved says whether the picture isn't what it was.
func (p *Picture) Moved() bool { return p.Status == Changed || p.Status == New || p.Status == Gone }

// Tags lists the picture's labels in one order.
func (p *Picture) Tags() []string {
	var out []string
	for _, k := range sortedKeys(p.Labels) {
		out = append(out, p.Labels[k])
	}
	return out
}

// LabelsJSON is the labels for the page's filters.
func (p *Picture) LabelsJSON() (string, error) {
	b, err := json.Marshal(p.Labels)
	return string(b), err
}

// Search is what the page's search box looks in.
func (p *Picture) Search() string {
	return strings.ToLower(strings.Join(append([]string{p.Group, p.Name, p.Note}, p.Tags()...), " "))
}

func sortedKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Page renders the gallery's page.
func (g *Gallery) Page() ([]byte, error) {
	v := pageView{Gallery: g, Changed: g.Count(Changed), New: g.Count(New), Gone: g.Count(Gone), Same: g.Count(Same)}
	v.Moved = v.Changed + v.New + v.Gone
	groups := map[string]*groupView{}
	filters := map[string]*filterView{}
	have := map[string]bool{}
	for _, p := range g.Pictures {
		gv := groups[p.Group]
		if gv == nil {
			gv = &groupView{Name: p.Group, ID: fmt.Sprintf("group-%d", len(groups)+1)}
			groups[p.Group] = gv
			v.Groups = append(v.Groups, gv)
		}
		gv.Pictures = append(gv.Pictures, p)
		if p.Moved() {
			gv.Changed++
		}
		for _, k := range sortedKeys(p.Labels) {
			f := filters[k]
			if f == nil {
				f = &filterView{Name: k}
				filters[k] = f
				v.Filters = append(v.Filters, f)
			}
			if value := p.Labels[k]; !have[k+"\x00"+value] {
				have[k+"\x00"+value] = true
				f.Values = append(f.Values, value)
			}
		}
	}
	sort.SliceStable(v.Filters, func(i, j int) bool { return v.Filters[i].Name < v.Filters[j].Name })
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write makes the page in out: index.html, the pictures and gallery.json.
// It replaces a gallery that is there, and nothing else.
func (g *Gallery) Write(out string) error {
	entries, err := os.ReadDir(out)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		if !ours(out) {
			return fmt.Errorf("%w: %s", ErrNotOurs, out)
		}
		for _, name := range []string{"index.html", RecordFile, "after", "before", "diff"} {
			if err := os.RemoveAll(filepath.Join(out, name)); err != nil {
				return err
			}
		}
	}
	g.Schema = Schema
	g.name()
	for _, p := range g.Pictures {
		diff := p.Diff
		for _, one := range []struct {
			from, kind string
			to         *string
		}{{p.after, "after", &p.After}, {p.before, "before", &p.Before}, {diff, "diff", &p.Diff}} {
			if one.from == "" {
				continue
			}
			rel := one.kind + "/" + p.File
			if err := copyFile(one.from, filepath.Join(out, filepath.FromSlash(rel))); err != nil {
				return err
			}
			*one.to = (&url.URL{Path: rel}).String()
		}
	}
	page, err := g.Page()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "index.html"), page, 0o644); err != nil {
		return err
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, RecordFile), append(b, '\n'), 0o644)
}

func ours(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, RecordFile))
	var was struct {
		Schema string `json:"schema"`
	}
	return err == nil && json.Unmarshal(b, &was) == nil && was.Schema == Schema
}

func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, in); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

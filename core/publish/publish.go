// Package publish lays plan and evidence pages out as a static site with
// stable links: one folder per ticket, a file per page version, a copy of
// the newest page of each kind, and index pages. The site is plain files,
// so any static host can serve it.
package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/render"
)

// Manifest is the record of a ticket's pages, kept as pages.json in its folder.
const Manifest = "pages.json"

// Kinds of page, as the pages name themselves.
const (
	KindPlan     = "plan"
	KindEvidence = "evidence"
)

// Entry is one published page version.
type Entry struct {
	Kind      string `json:"kind"`
	File      string `json:"file"`
	SHA256    string `json:"sha256"`
	Title     string `json:"title,omitempty"`
	Status    string `json:"status,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Commit    string `json:"commit,omitempty"`
	Published string `json:"published"`
}

type manifest struct {
	Ticket string  `json:"ticket"`
	Pages  []Entry `json:"pages"`
}

// Result says where one page went.
type Result struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`   // the version's path in the site
	Latest string `json:"latest"` // the stable path of the newest page of this kind
	New    bool   `json:"new"`    // false when this exact page was already published
}

var (
	reKey  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	reMeta = regexp.MustCompile(`<meta name="proofstack-([a-z]+)" content="([^"]*)">`)
)

// ErrNotAPage is returned for a file that no proofstack command wrote.
var ErrNotAPage = errors.New("not a proofstack page")

// ReadMeta reads what a page says about itself.
func ReadMeta(page []byte) (render.Meta, error) {
	head := page
	if i := strings.Index(string(page), "</head>"); i >= 0 {
		head = page[:i]
	}
	var m render.Meta
	for _, g := range reMeta.FindAllSubmatch(head, -1) {
		v := html.UnescapeString(string(g[2]))
		switch string(g[1]) {
		case "page":
			m.Page = v
		case "title":
			m.Title = v
		case "ticket":
			m.Ticket = v
		case "status":
			m.Status = v
		case "summary":
			m.Summary = v
		case "commit":
			m.Commit = v
		}
	}
	if m.Page != KindPlan && m.Page != KindEvidence {
		return m, ErrNotAPage
	}
	return m, nil
}

// TicketFor picks the ticket for a set of pages: the one given, or the one
// every page names.
func TicketFor(given string, metas []render.Meta) (string, error) {
	if given != "" {
		return given, CheckKey(given)
	}
	key := ""
	for _, m := range metas {
		switch {
		case m.Ticket == "":
			return "", fmt.Errorf("the %s page %q names no ticket", m.Page, m.Title)
		case key != "" && m.Ticket != key:
			return "", fmt.Errorf("the pages name different tickets (%s and %s)", key, m.Ticket)
		}
		key = m.Ticket
	}
	if key == "" {
		return "", errors.New("no pages given")
	}
	return key, CheckKey(key)
}

// CheckKey makes sure a ticket key is safe to use as a folder name.
func CheckKey(key string) error {
	if !reKey.MatchString(key) || strings.Contains(key, "..") {
		return fmt.Errorf("ticket %q can't be a folder name: use letters, digits, '.', '_' and '-'", key)
	}
	return nil
}

// Publish copies pages into site under ticket and rewrites the ticket's
// and the site's index pages. Publishing a page that is already there
// changes nothing.
func Publish(site, ticket string, sources []string, now time.Time) ([]Result, error) {
	if err := CheckKey(ticket); err != nil {
		return nil, err
	}
	dir := filepath.Join(site, ticket)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	man, err := readManifest(dir, ticket)
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, src := range sources {
		page, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		meta, err := ReadMeta(page)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		sum := sha256.Sum256(page)
		hash := hex.EncodeToString(sum[:])
		r := Result{Source: src, Kind: meta.Page}
		if e := find(man.Pages, hash); e != nil {
			r.Path = filepath.ToSlash(filepath.Join(ticket, e.File))
		} else {
			e := Entry{
				Kind: meta.Page, File: fmt.Sprintf("%s-%s.html", meta.Page, hash[:12]), SHA256: hash,
				Title: meta.Title, Status: meta.Status, Summary: meta.Summary, Commit: meta.Commit,
				Published: now.UTC().Format(time.RFC3339),
			}
			if err := writeFile(filepath.Join(dir, e.File), page); err != nil {
				return nil, err
			}
			man.Pages = append(man.Pages, e)
			r.Path, r.New = filepath.ToSlash(filepath.Join(ticket, e.File)), true
		}
		r.Latest = ticket + "/" + meta.Page + ".html"
		out = append(out, r)
	}
	// The newest page of each kind also lives at a path that never changes.
	for _, kind := range []string{KindPlan, KindEvidence} {
		if e := newest(man.Pages, kind); e != nil {
			page, err := os.ReadFile(filepath.Join(dir, e.File))
			if err != nil {
				return nil, err
			}
			if err := writeFile(filepath.Join(dir, kind+".html"), page); err != nil {
				return nil, err
			}
		}
	}
	b, _ := json.MarshalIndent(man, "", "  ")
	if err := writeFile(filepath.Join(dir, Manifest), append(b, '\n')); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "index.html"), ticketIndex(man)); err != nil {
		return nil, err
	}
	idx, err := siteIndex(site)
	if err != nil {
		return nil, err
	}
	return out, writeFile(filepath.Join(site, "index.html"), idx)
}

func readManifest(dir, ticket string) (*manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, Manifest))
	if errors.Is(err, os.ErrNotExist) {
		return &manifest{Ticket: ticket}, nil
	}
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, Manifest), err)
	}
	m.Ticket = ticket
	return &m, nil
}

func find(pages []Entry, hash string) *Entry {
	for i := range pages {
		if pages[i].SHA256 == hash {
			return &pages[i]
		}
	}
	return nil
}

// newest is the last page of a kind published; the manifest is in publish order.
func newest(pages []Entry, kind string) *Entry {
	for i := len(pages) - 1; i >= 0; i-- {
		if pages[i].Kind == kind {
			return &pages[i]
		}
	}
	return nil
}

// writeFile writes through a temporary file, so a reader never sees half a page.
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".publish-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func ticketIndex(m *manifest) []byte {
	v := render.IndexView{Title: m.Ticket, Heading: m.Ticket, Sub: "Test plans and evidence, newest first", Up: "../index.html"}
	for _, kind := range []string{KindPlan, KindEvidence} {
		if e := newest(m.Pages, kind); e != nil {
			v.Latest = append(v.Latest, render.IndexLink{Label: "Latest " + kind, Href: kind + ".html", Note: e.Summary})
		}
	}
	for i := len(m.Pages) - 1; i >= 0; i-- {
		e := m.Pages[i]
		v.Rows = append(v.Rows, render.IndexRow{
			Kind: e.Kind, Href: e.File, Title: e.Title, Status: e.Status, Summary: e.Summary,
			Commit: e.Commit, When: when(e.Published),
		})
	}
	return render.IndexPage(v)
}

// siteIndex lists every ticket folder that has a manifest, newest activity first.
func siteIndex(site string) ([]byte, error) {
	ents, err := os.ReadDir(site)
	if err != nil {
		return nil, err
	}
	type tk struct {
		key  string
		last Entry
		n    int
	}
	var tks []tk
	for _, d := range ents {
		if !d.IsDir() || CheckKey(d.Name()) != nil {
			continue
		}
		m, err := readManifest(filepath.Join(site, d.Name()), d.Name())
		if err != nil {
			return nil, err
		}
		if len(m.Pages) == 0 {
			continue
		}
		tks = append(tks, tk{d.Name(), m.Pages[len(m.Pages)-1], len(m.Pages)})
	}
	sort.SliceStable(tks, func(a, b int) bool {
		if tks[a].last.Published != tks[b].last.Published {
			return tks[a].last.Published > tks[b].last.Published
		}
		return tks[a].key < tks[b].key
	})
	v := render.IndexView{Title: "Proofstack", Heading: "Tickets", Sub: "Each ticket's test plans and evidence"}
	for _, t := range tks {
		v.Rows = append(v.Rows, render.IndexRow{
			Kind: "ticket", Href: t.key + "/index.html", Title: t.key + " · " + t.last.Title,
			Summary: plural(t.n, "page"), When: when(t.last.Published),
		})
	}
	return render.IndexPage(v), nil
}

func when(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return rfc
	}
	return t.UTC().Format("Jan 2, 2006 15:04 UTC")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

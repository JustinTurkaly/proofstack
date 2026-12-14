// Package publish lays plan and evidence pages, and recorded walkthroughs,
// out as a static site with stable links: one folder per ticket, a file per
// version, a copy of the newest of each kind, and index pages. The site is
// plain files, so any static host can serve it.
package publish

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path"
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
	// KindRecording is a recorded walkthrough (run --record): a GIF or MP4.
	KindRecording = "recording"
)

// maxRecording is the largest recording published; static hosts such as
// Cloudflare Pages refuse files over 25 MiB.
const maxRecording = 25 << 20

// recordingTypes are the recordings published, by extension, with the
// content type their bytes must have.
var recordingTypes = map[string]string{".gif": "image/gif", ".mp4": "video/mp4"}

// Entry is one published page version.
type Entry struct {
	Kind    string `json:"kind"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Title   string `json:"title,omitempty"`
	Status  string `json:"status,omitempty"`
	Summary string `json:"summary,omitempty"`
	Commit  string `json:"commit,omitempty"`
	// When orders the versions: the run's start for evidence, else when it
	// was published.
	When      string `json:"when"`
	Published string `json:"published"`
}

type manifest struct {
	Ticket string  `json:"ticket"`
	Pages  []Entry `json:"pages"` // in publish order
}

// Page is a page or recording to publish, already read.
type Page struct {
	Source string
	Data   []byte
	Meta   render.Meta
	Ext    string // the file extension: empty for a page (.html), .gif or .mp4 for a recording
}

// Recording reads a recorded walkthrough to publish beside pages: a GIF or
// MP4 no bigger than 25 MiB. title and when describe it, as a page's meta
// tags would.
func Recording(source string, data []byte, title, when string) (Page, error) {
	ext := strings.ToLower(filepath.Ext(source))
	want, ok := recordingTypes[ext]
	switch {
	case !ok:
		return Page{}, fmt.Errorf("%s: publish recordings as .gif or .mp4", source)
	case len(data) > maxRecording:
		return Page{}, fmt.Errorf("%s is %d MB; static hosts take files up to 25 MB", source, len(data)>>20)
	case http.DetectContentType(data) != want:
		return Page{}, fmt.Errorf("%s is not a %s file", source, strings.TrimPrefix(ext, "."))
	}
	return Page{Source: source, Data: data, Ext: ext, Meta: render.Meta{Page: KindRecording, Title: title, When: when}}, nil
}

// latestName is the path that never changes for the newest of a kind.
func latestName(kind, ext string) string {
	if kind == KindRecording {
		return "walkthrough" + ext
	}
	return kind + ".html"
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
	reKey   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	reMeta  = regexp.MustCompile(`<meta name="proofstack-([a-z]+)" content="([^"]*)">`)
	reFile  = regexp.MustCompile(`^((plan|evidence)-[0-9a-f]{12}\.html|recording-[0-9a-f]{12}\.(gif|mp4))$`)
	reHash  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	headEnd = []byte("</head>")
)

// ErrNotAPage is returned for a file that no proofstack command wrote.
var ErrNotAPage = errors.New("not a proofstack page")

// ReadMeta reads what a page says about itself.
func ReadMeta(page []byte) (render.Meta, error) {
	head := page
	if i := bytes.Index(page, headEnd); i >= 0 {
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
		case "when":
			m.When = v
		}
	}
	if m.Page != KindPlan && m.Page != KindEvidence {
		return m, ErrNotAPage
	}
	return m, nil
}

// ErrMixedTickets is returned when the pages name more than one ticket.
var ErrMixedTickets = errors.New("the pages name different tickets")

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
			return "", fmt.Errorf("%w (%s and %s)", ErrMixedTickets, key, m.Ticket)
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
	if !reKey.MatchString(key) || strings.Contains(key, "..") || strings.HasSuffix(key, ".html") || strings.HasSuffix(key, ".json") {
		return fmt.Errorf("ticket %q can't be a folder name: use letters, digits, '.', '_' and '-', not ending in .html or .json", key)
	}
	return nil
}

// Publish copies pages into site under ticket and rewrites the ticket's
// and the site's index pages. Publishing a page that is already there
// changes nothing.
func Publish(site, ticket string, pages []Page, now time.Time) ([]Result, error) {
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
	stamp := now.UTC().Format(time.RFC3339)
	var out []Result
	for _, pg := range pages {
		ext := pg.Ext
		if ext == "" {
			ext = ".html"
		}
		sum := sha256.Sum256(pg.Data)
		hash := hex.EncodeToString(sum[:])
		e, isNew := find(man.Pages, hash), false
		if e == nil {
			when := pg.Meta.When
			if _, err := time.Parse(time.RFC3339, when); err != nil {
				when = stamp
			}
			man.Pages = append(man.Pages, Entry{
				Kind: pg.Meta.Page, File: fmt.Sprintf("%s-%s%s", pg.Meta.Page, hash[:12], ext), SHA256: hash,
				Title: pg.Meta.Title, Status: pg.Meta.Status, Summary: pg.Meta.Summary, Commit: pg.Meta.Commit,
				When: when, Published: stamp,
			})
			e, isNew = &man.Pages[len(man.Pages)-1], true
		}
		// Write the version even when it was published before, in case its
		// file went missing; the bytes are the same.
		if err := writeFile(filepath.Join(dir, e.File), pg.Data); err != nil {
			return nil, err
		}
		out = append(out, Result{
			Source: pg.Source, Kind: e.Kind, New: isNew,
			Path: path.Join(ticket, e.File), Latest: path.Join(ticket, latestName(e.Kind, path.Ext(e.File))),
		})
	}
	// The newest of each kind also lives at a path that never changes.
	for _, l := range latest(man.Pages) {
		page, err := os.ReadFile(filepath.Join(dir, l.entry.File))
		if err != nil {
			return nil, fmt.Errorf("%s is in %s but its file is missing: publish it again", l.entry.File, Manifest)
		}
		if err := writeFile(filepath.Join(dir, l.name), page); err != nil {
			return nil, err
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

// readManifest reads a ticket's record, refusing entries that could point
// outside the folder.
func readManifest(dir, ticket string) (*manifest, error) {
	file := filepath.Join(dir, Manifest)
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return &manifest{Ticket: ticket}, nil
	}
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	for i, e := range m.Pages {
		if !reFile.MatchString(e.File) || !strings.HasPrefix(e.File, e.Kind+"-") || !reHash.MatchString(e.SHA256) ||
			!strings.HasPrefix(e.SHA256, e.File[len(e.Kind)+1:len(e.File)-len(path.Ext(e.File))]) {
			return nil, fmt.Errorf("%s: entry %d is not a page this tool wrote", file, i+1)
		}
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

// byNewest lists the versions newest first: by When, then the one
// published later.
func byNewest(pages []Entry) []Entry {
	out := make([]Entry, len(pages))
	for i := range pages {
		out[i] = pages[len(pages)-1-i]
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].When > out[b].When })
	return out
}

// latestFile is the newest version of a kind and the path it is copied to.
type latestFile struct {
	name, label string
	entry       Entry
}

// latest lists the newest plan, evidence page, GIF and MP4, in that order.
func latest(pages []Entry) []latestFile {
	var out []latestFile
	for _, k := range []struct{ kind, ext, label string }{
		{KindPlan, ".html", "Latest plan"},
		{KindEvidence, ".html", "Latest evidence"},
		{KindRecording, ".gif", "Latest walkthrough"},
		{KindRecording, ".mp4", "Latest walkthrough (video)"},
	} {
		for _, e := range byNewest(pages) {
			if e.Kind == k.kind && path.Ext(e.File) == k.ext {
				out = append(out, latestFile{latestName(k.kind, k.ext), k.label, e})
				break
			}
		}
	}
	return out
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
	for _, l := range latest(m.Pages) {
		v.Latest = append(v.Latest, render.IndexLink{Label: l.label, Href: l.name, Note: l.entry.Summary})
	}
	for _, e := range byNewest(m.Pages) {
		v.Rows = append(v.Rows, render.IndexRow{
			Kind: e.Kind, Href: e.File, Title: e.Title, Status: e.Status, Summary: e.Summary,
			Commit: e.Commit, When: when(e.When),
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
		tks = append(tks, tk{d.Name(), byNewest(m.Pages)[0], len(m.Pages)})
	}
	sort.SliceStable(tks, func(a, b int) bool {
		if tks[a].last.When != tks[b].last.When {
			return tks[a].last.When > tks[b].last.When
		}
		return tks[a].key < tks[b].key
	})
	v := render.IndexView{Title: "Proofstack", Heading: "Tickets", Sub: "Each ticket's test plans and evidence"}
	for _, t := range tks {
		v.Rows = append(v.Rows, render.IndexRow{
			Kind: "ticket", Href: t.key + "/index.html", Title: t.key + " · " + t.last.Title,
			Summary: plural(t.n, "page"), When: when(t.last.When),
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

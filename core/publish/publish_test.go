package publish

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/render"
)

// page writes a page to dir and returns it read back, as the CLI reads it.
// m.When stands in for the time an evidence page carries.
func page(t *testing.T, dir, name string, m render.Meta) Page {
	t.Helper()
	b, err := render.PlanPage(m, map[string]string{"x": name}, false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Page == KindEvidence {
		s := strings.Replace(string(b), `content="plan"`, `content="evidence"`, 1)
		b = []byte(s)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMeta(b)
	if err != nil {
		t.Fatal(err)
	}
	got.When = m.When
	return Page{Source: p, Data: b, Meta: got}
}

func entries(t *testing.T, site, key string) []Entry {
	t.Helper()
	var m manifest
	b, err := os.ReadFile(filepath.Join(site, key, Manifest))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Pages
}

func TestReadMeta(t *testing.T) {
	b, _ := render.PlanPage(render.Meta{Title: `Sync "A" & B`, Ticket: "DEMO-1", Status: "Draft · v2"}, nil, false)
	m, err := ReadMeta(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.Page != KindPlan || m.Title != `Sync "A" & B` || m.Ticket != "DEMO-1" || m.Status != "Draft · v2" {
		t.Fatalf("got %+v", m)
	}
	if _, err := ReadMeta([]byte("<html><head><title>x</title></head></html>")); err != ErrNotAPage {
		t.Fatalf("a plain page: got %v", err)
	}
}

func TestPublishIsIdempotentAndNewestFirst(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	plan := page(t, src, "plan.html", render.Meta{Title: "Plan", Ticket: "DEMO-1"})
	ev1 := page(t, src, "ev1.html", render.Meta{Page: KindEvidence, Title: "Run one", Ticket: "DEMO-1", Status: "failed"})
	ev2 := page(t, src, "ev2.html", render.Meta{Page: KindEvidence, Title: "Run two", Ticket: "DEMO-1", Status: "passed"})
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	r, err := Publish(site, "DEMO-1", []Page{plan, ev1}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if !r[0].New || !r[1].New || r[1].Latest != "DEMO-1/evidence.html" {
		t.Fatalf("first publish: %+v", r)
	}
	r, err = Publish(site, "DEMO-1", []Page{ev1, plan}, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r[0].New || r[1].New {
		t.Fatalf("publishing again made new entries: %+v", r)
	}
	if got := entries(t, site, "DEMO-1"); len(got) != 2 {
		t.Fatalf("got %d entries after publishing twice", len(got))
	}
	if _, err := Publish(site, "DEMO-1", []Page{ev2}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	latest, _ := os.ReadFile(filepath.Join(site, "DEMO-1", "evidence.html"))
	if string(latest) != string(ev2.Data) {
		t.Fatal("evidence.html is not the newest evidence page")
	}
	idx, _ := os.ReadFile(filepath.Join(site, "DEMO-1", "index.html"))
	s := string(idx)
	two, one, p := strings.Index(s, "Run two"), strings.Index(s, "Run one"), strings.Index(s, ">Plan<")
	if two < 0 || one < 0 || p < 0 || !(two < one && one < p) {
		t.Fatalf("index not newest first (%d, %d, %d)", two, one, p)
	}
	top, _ := os.ReadFile(filepath.Join(site, "index.html"))
	if !strings.Contains(string(top), `href="DEMO-1/index.html"`) {
		t.Fatal("site index doesn't list the ticket")
	}
}

func TestSiteIndexNewestTicketFirst(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	a := page(t, src, "a.html", render.Meta{Title: "A", Ticket: "AAA-1"})
	b := page(t, src, "b.html", render.Meta{Title: "B", Ticket: "BBB-1"})
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if _, err := Publish(site, "BBB-1", []Page{b}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(site, "AAA-1", []Page{a}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	top, _ := os.ReadFile(filepath.Join(site, "index.html"))
	if i, j := strings.Index(string(top), "AAA-1/"), strings.Index(string(top), "BBB-1/"); i < 0 || j < 0 || i > j {
		t.Fatal("the ticket published last should come first")
	}
}

func TestTicketKeys(t *testing.T) {
	for _, bad := range []string{"", "..", "../x", "a/b", `a\b`, ".hidden", "a..b", strings.Repeat("a", 65), "index.html", "pages.json"} {
		if CheckKey(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, ok := range []string{"DEMO-142", "PROJ_1", "v1.2"} {
		if err := CheckKey(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	if _, err := Publish(t.TempDir(), "../out", nil, time.Now()); err == nil {
		t.Fatal("published outside the site")
	}
}

func TestTicketFor(t *testing.T) {
	one := render.Meta{Page: KindPlan, Ticket: "A-1"}
	if k, err := TicketFor("", []render.Meta{one, one}); err != nil || k != "A-1" {
		t.Fatalf("got %q, %v", k, err)
	}
	if _, err := TicketFor("", []render.Meta{one, {Page: KindPlan, Ticket: "B-1"}}); !errors.Is(err, ErrMixedTickets) {
		t.Fatalf("mixed tickets: got %v", err)
	}
	if _, err := TicketFor("", []render.Meta{{Page: KindPlan}}); err == nil {
		t.Fatal("a page with no ticket was accepted")
	}
	if k, err := TicketFor("C-1", []render.Meta{{Page: KindPlan}}); err != nil || k != "C-1" {
		t.Fatalf("given ticket: got %q, %v", k, err)
	}
}

func TestNewestIsTheLatestRunNotTheLastPublished(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	newer := page(t, src, "new.html", render.Meta{Page: KindEvidence, Title: "Tuesday run", Ticket: "D-1", When: "2026-12-02T10:00:00Z"})
	older := page(t, src, "old.html", render.Meta{Page: KindEvidence, Title: "Monday run", Ticket: "D-1", When: "2026-12-01T10:00:00Z"})
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	if _, err := Publish(site, "D-1", []Page{newer}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(site, "D-1", []Page{older}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	latest, _ := os.ReadFile(filepath.Join(site, "D-1", "evidence.html"))
	if string(latest) != string(newer.Data) {
		t.Fatal("an older run published later replaced the latest evidence")
	}
	idx, _ := os.ReadFile(filepath.Join(site, "D-1", "index.html"))
	if i, j := strings.Index(string(idx), "Tuesday run"), strings.Index(string(idx), "Monday run"); i < 0 || j < 0 || i > j {
		t.Fatal("the index is not ordered by run time")
	}
}

func TestMissingVersionFileIsRestored(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	p := page(t, src, "plan.html", render.Meta{Title: "Plan", Ticket: "D-1"})
	r, err := Publish(site, "D-1", []Page{p}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(site, r[0].Path)); err != nil {
		t.Fatal(err)
	}
	r, err = Publish(site, "D-1", []Page{p}, time.Now())
	if err != nil || r[0].New {
		t.Fatalf("republish: %+v, %v", r, err)
	}
	if b, err := os.ReadFile(filepath.Join(site, r[0].Path)); err != nil || string(b) != string(p.Data) {
		t.Fatal("the missing version file was not written again")
	}
}

func TestBadManifestIsRefused(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	p := page(t, src, "plan.html", render.Meta{Title: "Plan", Ticket: "D-1"})
	if err := os.MkdirAll(filepath.Join(site, "D-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := `{"ticket":"D-1","pages":[{"kind":"plan","file":"../../outside.html","sha256":"` + strings.Repeat("a", 64) + `","when":"2026-12-01T10:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(site, "D-1", Manifest), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(site, "D-1", []Page{p}, time.Now()); err == nil || !strings.Contains(err.Error(), "not a page this tool wrote") {
		t.Fatalf("got %v", err)
	}
}

func TestIndexLinksAndStatusClass(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	p := page(t, src, "plan.html", render.Meta{Ticket: "D-1", Status: "Draft · v3"})
	if _, err := Publish(site, "D-1", []Page{p}, time.Now()); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(site, "D-1", "index.html"))
	s := string(idx)
	if !strings.Contains(s, `">plan-`) {
		t.Error("a page with no title has no link text")
	}
	if strings.Contains(s, `class="s-Draft`) {
		t.Error("a plan's status became a class")
	}
}

// gif is the smallest GIF there is: one transparent pixel.
var gif = []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")

// HONEY-179: a recording publishes beside the run's evidence page, at a
// version path and at walkthrough.gif, and the ticket's index lists it.
func TestPublishRecording(t *testing.T) {
	src, site := t.TempDir(), t.TempDir()
	ev := page(t, src, "ev.html", render.Meta{Page: KindEvidence, Title: "Run", Ticket: "DEMO-1", When: "2026-12-01T10:00:00Z"})
	rec, err := Recording(filepath.Join(src, "walkthrough.gif"), gif, "Walkthrough of Run", ev.Meta.When)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Publish(site, "DEMO-1", []Page{ev, rec}, time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if r[1].Kind != KindRecording || !strings.HasPrefix(r[1].Path, "DEMO-1/recording-") || !strings.HasSuffix(r[1].Path, ".gif") ||
		r[1].Latest != "DEMO-1/walkthrough.gif" {
		t.Fatalf("recording went to %+v", r[1])
	}
	for _, p := range []string{r[1].Path, r[1].Latest} {
		if b, err := os.ReadFile(filepath.Join(site, filepath.FromSlash(p))); err != nil || string(b) != string(gif) {
			t.Errorf("%s does not hold the GIF (%v)", p, err)
		}
	}
	idx, _ := os.ReadFile(filepath.Join(site, "DEMO-1", "index.html"))
	if !strings.Contains(string(idx), `href="walkthrough.gif"`) || !strings.Contains(string(idx), "Walkthrough of Run") {
		t.Error("the ticket index does not list the recording")
	}
	// The manifest, recording and all, reads back.
	if _, err := Publish(site, "DEMO-1", []Page{rec}, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("publishing again: %v", err)
	}
}

func TestRecordingIsCheckedBeforePublishing(t *testing.T) {
	for name, c := range map[string]struct {
		file string
		data []byte
	}{
		"not a recording": {"notes.txt", gif},
		"not a GIF":       {"walkthrough.gif", []byte("<html>not a picture</html>")},
		"not an MP4":      {"walkthrough.mp4", gif},
		"too big":         {"walkthrough.gif", append(append([]byte{}, gif...), make([]byte, maxRecording)...)},
	} {
		if _, err := Recording(c.file, c.data, "x", ""); err == nil {
			t.Errorf("%s: published", name)
		}
	}
}

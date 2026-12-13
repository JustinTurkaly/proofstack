package publish

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/render"
)

func page(t *testing.T, dir, name string, m render.Meta) string {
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
	return p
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

	r, err := Publish(site, "DEMO-1", []string{plan, ev1}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if !r[0].New || !r[1].New || r[1].Latest != "DEMO-1/evidence.html" {
		t.Fatalf("first publish: %+v", r)
	}
	r, err = Publish(site, "DEMO-1", []string{ev1, plan}, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r[0].New || r[1].New {
		t.Fatalf("publishing again made new entries: %+v", r)
	}
	if got := entries(t, site, "DEMO-1"); len(got) != 2 {
		t.Fatalf("got %d entries after publishing twice", len(got))
	}
	if _, err := Publish(site, "DEMO-1", []string{ev2}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	latest, _ := os.ReadFile(filepath.Join(site, "DEMO-1", "evidence.html"))
	want, _ := os.ReadFile(ev2)
	if string(latest) != string(want) {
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
	if _, err := Publish(site, "BBB-1", []string{b}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(site, "AAA-1", []string{a}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	top, _ := os.ReadFile(filepath.Join(site, "index.html"))
	if i, j := strings.Index(string(top), "AAA-1/"), strings.Index(string(top), "BBB-1/"); i < 0 || j < 0 || i > j {
		t.Fatal("the ticket published last should come first")
	}
}

func TestTicketKeys(t *testing.T) {
	for _, bad := range []string{"", "..", "../x", "a/b", `a\b`, ".hidden", "a..b", strings.Repeat("a", 65)} {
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
	if _, err := TicketFor("", []render.Meta{one, {Page: KindPlan, Ticket: "B-1"}}); err == nil {
		t.Fatal("mixed tickets were accepted")
	}
	if _, err := TicketFor("", []render.Meta{{Page: KindPlan}}); err == nil {
		t.Fatal("a page with no ticket was accepted")
	}
	if k, err := TicketFor("C-1", []render.Meta{{Page: KindPlan}}); err != nil || k != "C-1" {
		t.Fatalf("given ticket: got %q, %v", k, err)
	}
}

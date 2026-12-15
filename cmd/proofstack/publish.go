package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/publish"
	"github.com/JustinTurkaly/proofstack/core/render"
	"github.com/JustinTurkaly/proofstack/core/style"
	"github.com/JustinTurkaly/proofstack/core/term"
)

// publishPage is where one page went, as publish --json reports it.
type publishPage struct {
	publish.Result
	Title     string `json:"title"`
	URL       string `json:"url"`
	LatestURL string `json:"latest_url"`
}

// publish copies plan and evidence pages, and recorded walkthroughs, into a
// static site folder.
func (a *app) publish(args []string) error {
	fs := newFlags("publish")
	site := fs.String("site", "site", "site folder to publish into")
	ticket := fs.String("ticket", "", "ticket key the pages belong to (default: the ticket the pages name)")
	base := fs.String("base-url", os.Getenv("PROOFSTACK_SITE_URL"), "the site's address, to print full links (default $PROOFSTACK_SITE_URL)")
	styleFlag := fs.String("style", "", "restyle the pages for this publish only: a built-in name, a name in proofstack-styles/, or a .css file; the index pages use the repo's style unless this is set")
	files, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	// The site's index pages take the repo's style. --style also restyles
	// each page published, without changing the repo's setting.
	indexStyle, err := pageStyle(".", *styleFlag)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return badInput("give the pages to publish, such as plan.html and evidence.html, and any recordings", "no pages given")
	}
	var pages []publish.Page
	var metas []render.Meta
	var recordings []string
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext == ".gif" || ext == ".mp4" {
			recordings = append(recordings, f) // read once the pages say when and what
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return badInput("check the path", "%v", err)
		}
		m, err := publish.ReadMeta(b)
		if errors.Is(err, publish.ErrNotAPage) {
			return badInput("publish pages written by proofstack plan, run --html or evidence", "%s is not a proofstack page", f)
		}
		if *styleFlag != "" {
			b = style.Apply(b, indexStyle)
		}
		pages = append(pages, publish.Page{Source: f, Data: b, Meta: m})
		metas = append(metas, m)
	}
	// A recording takes its time and title from the evidence page published
	// with it, so it lists beside that run.
	title, when := "Recorded walkthrough", time.Now().UTC().Format(time.RFC3339)
	for _, m := range metas {
		if m.Page == publish.KindEvidence {
			title, when = "Walkthrough of "+m.Title, m.When
			break
		}
	}
	for _, f := range recordings {
		b, err := os.ReadFile(f)
		if err != nil {
			return badInput("check the path", "%v", err)
		}
		t := title
		// run --record names a browser clip after its scenario: 01-sc-1.gif.
		if stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)); stem != "walkthrough" {
			t = strings.Replace(title, "Walkthrough of ", "", 1) + " · clip " + stem
		}
		pg, err := publish.Recording(f, b, t, when)
		if err != nil {
			return badInput("publish the GIF or MP4 that run --record wrote", "%v", err)
		}
		pages = append(pages, pg)
	}
	key, err := publish.TicketFor(*ticket, metas)
	if errors.Is(err, publish.ErrMixedTickets) {
		return badInput("publish each ticket's pages separately", "%v", err)
	}
	if err != nil {
		return badInput("pass --ticket KEY", "%v", err)
	}
	if *base != "" {
		u, err := url.Parse(*base)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return badInput("give the site's address, such as https://you.github.io/repo/", "--base-url %q is not a web address", *base)
		}
	}
	results, err := publish.Publish(*site, key, pages, time.Now())
	if err != nil {
		return err
	}
	for _, idx := range []string{filepath.Join(*site, "index.html"), filepath.Join(*site, key, "index.html")} {
		b, err := os.ReadFile(idx)
		if err != nil {
			return err
		}
		if err := os.WriteFile(idx, style.Apply(b, indexStyle), 0o644); err != nil {
			return err
		}
	}
	link := func(p string) string {
		if *base == "" {
			return p
		}
		return strings.TrimRight(*base, "/") + "/" + p
	}
	titles := map[string]string{}
	for _, p := range pages {
		titles[p.Source] = p.Meta.Title
	}
	out := make([]publishPage, len(results))
	for i, r := range results {
		out[i] = publishPage{Result: r, Title: titles[r.Source], URL: link(r.Path), LatestURL: link(r.Latest)}
	}
	index := link(key + "/index.html")
	return a.result(map[string]any{"ticket": key, "site": *site, "index": index, "pages": out}, func(w io.Writer) {
		st := term.For(w)
		for _, p := range out {
			state, mark := "published", st.Mark("done")
			if !p.New {
				state, mark = "already published", st.Mark("skipped")
			}
			fmt.Fprintf(w, "%s%s %s: %s\n  %s: %s\n", mark, state, p.Source, st.Blue(p.URL), st.Dim("latest "+p.Kind), st.Blue(p.LatestURL))
		}
		fmt.Fprintf(w, "index for %s: %s\n", st.Bold(key), st.Blue(index))
	})
}

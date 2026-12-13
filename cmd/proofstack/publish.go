package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/publish"
	"github.com/JustinTurkaly/proofstack/core/render"
)

// publishPage is where one page went, as publish --json reports it.
type publishPage struct {
	publish.Result
	URL       string `json:"url"`
	LatestURL string `json:"latest_url"`
}

// publish copies plan and evidence pages into a static site folder.
func (a *app) publish(args []string) error {
	fs := newFlags("publish")
	site := fs.String("site", "site", "site folder to publish into")
	ticket := fs.String("ticket", "", "ticket key the pages belong to (default: the ticket the pages name)")
	base := fs.String("base-url", os.Getenv("PROOFSTACK_SITE_URL"), "the site's address, to print full links (default $PROOFSTACK_SITE_URL)")
	files, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return badInput("give the pages to publish, such as plan.html and evidence.html", "no pages given")
	}
	var pages []publish.Page
	var metas []render.Meta
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return badInput("check the path", "%v", err)
		}
		m, err := publish.ReadMeta(b)
		if errors.Is(err, publish.ErrNotAPage) {
			return badInput("publish pages written by proofstack plan, run --html or evidence", "%s is not a proofstack page", f)
		}
		pages = append(pages, publish.Page{Source: f, Data: b, Meta: m})
		metas = append(metas, m)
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
	link := func(p string) string {
		if *base == "" {
			return p
		}
		return strings.TrimRight(*base, "/") + "/" + p
	}
	out := make([]publishPage, len(results))
	for i, r := range results {
		out[i] = publishPage{Result: r, URL: link(r.Path), LatestURL: link(r.Latest)}
	}
	index := link(key + "/index.html")
	return a.result(map[string]any{"ticket": key, "site": *site, "index": index, "pages": out}, func(w io.Writer) {
		for _, p := range out {
			state := "published"
			if !p.New {
				state = "already published"
			}
			fmt.Fprintf(w, "%s %s: %s\n  latest %s: %s\n", state, p.Source, p.URL, p.Kind, p.LatestURL)
		}
		fmt.Fprintf(w, "index for %s: %s\n", key, index)
	})
}

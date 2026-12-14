package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/infer"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

type inferFile struct {
	File      string   `json:"file"`
	From      string   `json:"from"`
	Factories []string `json:"factories"`
	Written   bool     `json:"written"`
	Kept      string   `json:"kept,omitempty"` // why it wasn't written
}

// healthyDeps fails when a dependency the stores live on isn't healthy.
func healthyDeps(c *checked) error {
	for _, d := range c.s.report.Dependencies {
		if d.State == health.Stubbed {
			continue // nothing runs, so it has no stores
		}
		if !usable(d) {
			return storeError(&store.UnreachableError{Store: d.Name, Err: fmt.Errorf("%s isn't healthy (%s)", d.Name, why(d))}, c.s.inst.Name)
		}
	}
	return nil
}

// usable says a dependency's stores can be used: it's healthy, running with
// no health check of its own (as up accepts), or a one-off step, like a topic
// maker, that finished.
func usable(d *health.Part) bool {
	return d.State == health.Healthy || d.State == health.Running || d.State == health.Completed
}

// why is what the last check of a part saw, or its state.
func why(d *health.Part) string {
	if s, ok := d.Actual.(string); ok && s != "" {
		return s
	}
	if _, isString := d.Actual.(string); d.Actual != nil && !isString {
		return fmt.Sprint(d.Actual)
	}
	return d.State
}

// inferCmd runs envstack data infer [--force]: one factory per table, per
// topic with a registered schema and per POST operation in a service's
// OpenAPI file, written under envstack/factories.
func (a *app) inferCmd(args []string) error {
	force := false
	var rest []string
	for _, x := range args {
		if x == "--force" || x == "-force" {
			force = true
			continue
		}
		rest = append(rest, x)
	}
	pos, flags := splitArgs(rest)
	if len(pos) > 0 {
		return badInput("run envstack data infer [--force]", "data infer takes no arguments, got %q", pos[0])
	}
	ctx, stop := signalContext()
	defer stop()
	c, _, err := a.attach(ctx, "data infer", flags)
	if err != nil {
		return err
	}
	defer c.unlock()
	dir := c.s.inst.Dir
	if err := healthyDeps(c); err != nil {
		return err
	}
	comps := components(c.real)
	list, err := store.List(ctx, comps)
	if err != nil {
		return storeError(err, c.s.inst.Name)
	}
	var tables, topics []*store.Schema
	var skips []infer.Skip
	for _, info := range list {
		switch info.Kind {
		case "postgres", "pulsar":
		case "aerospike":
			skips = append(skips, infer.Skip{Store: info.Name, Why: "an Aerospike set has no schema to draft from"})
			continue
		default:
			continue
		}
		st, err := store.Open(ctx, comps, info.Name)
		if err != nil {
			return storeError(err, c.s.inst.Name)
		}
		sc, err := st.Schema(ctx)
		if err != nil {
			return storeError(err, c.s.inst.Name)
		}
		if info.Kind == "postgres" {
			tables = append(tables, sc)
		} else {
			topics = append(topics, sc)
		}
	}

	// The files infer would write, so --force can drop what they held.
	targets := map[string]bool{}
	for _, sc := range tables {
		db := strings.Join(strings.SplitN(sc.Store, ".", 3)[:2], ".")
		targets[infer.FileFor(db)] = true
	}
	for _, sc := range topics {
		dep, _, _ := strings.Cut(sc.Store, ".")
		targets[infer.FileFor(dep)] = true
	}
	for _, n := range keysOf(c.s.f.Services) {
		if c.s.f.Services[n].OpenAPI != "" {
			targets[infer.FileFor(n+"_api")] = true
		}
	}
	lib, err := loadFactories(dir)
	if err != nil {
		return err
	}
	ex := &infer.Existing{ByStore: map[string]string{}, Files: map[string]string{}, Keys: map[string]string{}, Names: map[string]bool{}, Ops: map[string]string{}}
	for _, n := range lib.Names() {
		f := lib[n]
		if force && targets[filepath.ToSlash(f.File)] {
			continue
		}
		ex.Names[n] = true
		ex.Files[n] = f.File
		ex.Keys[n] = f.Key
		if f.Via == "" && f.Extends == "" && ex.ByStore[f.Store] == "" {
			ex.ByStore[f.Store] = n
		}
		if f.Via == "api" && f.Extends == "" && f.Request != nil {
			m := f.Request.Method
			if m == "" {
				m = "POST"
			}
			ex.Ops[infer.OpKey(f.Store, m, f.Request.Path)] = n
		}
	}
	names := map[string]bool{}
	for n := range ex.Names {
		names[n] = true
	}
	drafts, s1 := infer.Postgres(tables, ex, names)
	tdrafts, s2 := infer.Topics(topics, ex, names)
	drafts = append(drafts, tdrafts...)
	skips = append(append(skips, s1...), s2...)

	// Tables by their plural name, so an API path can ref their factory.
	known := map[string]string{}
	for _, d := range drafts {
		for _, f := range d.Factories {
			if f.Via == "" {
				known[tableOf(f.Store)] = f.Name
			}
		}
	}
	for st, n := range ex.ByStore {
		if _, ok := known[tableOf(st)]; !ok {
			known[tableOf(st)] = n
		}
	}
	for _, n := range keysOf(c.s.f.Services) {
		file := c.s.f.Services[n].OpenAPI
		if file == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return badInput("fix openapi: on service "+n+", relative to the stack file", "can't read the OpenAPI file: %v", err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
			return badInput("check that "+file+" is an OpenAPI document in YAML or JSON", "can't read %s: %v", file, err)
		}
		d, s := infer.OpenAPI(n, file, doc, known, ex, names)
		skips = append(skips, s...)
		if len(d.Factories) > 0 {
			drafts = append(drafts, d)
		}
	}

	files := []inferFile{}
	var written []string
	for _, d := range drafts {
		fi := inferFile{File: d.File, From: d.From, Factories: []string{}}
		for _, f := range d.Factories {
			fi.Factories = append(fi.Factories, f.Name)
		}
		path := filepath.Join(dir, filepath.FromSlash(d.File))
		if _, err := os.Stat(path); err == nil && !force {
			fi.Kept = "the file exists; pass --force to write over it"
		} else {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, infer.Render(d), 0o644); err != nil {
				return err
			}
			fi.Written = true
			written = append(written, d.File)
		}
		files = append(files, fi)
	}
	// Read every factory back, so a draft that doesn't load says so now.
	if _, err := factory.Load(dir); err != nil {
		var fe *factory.Error
		if errors.As(err, &fe) {
			ce := &cliError{Code: exitBadInput, Message: "infer wrote " + strings.Join(written, ", ") + " but the factories don't load: " + fe.Error(),
				Fix: "fix each problem in the drafted file, or delete it and report this as a bug"}
			for _, p := range fe.Problems {
				ce.Problems = append(ce.Problems, stackfile.Problem{File: p.File, Path: p.Path, Message: p.Message, Fix: p.Fix})
			}
			return ce
		}
		return err
	}
	guesses := infer.Guesses(drafts)
	if skips == nil {
		skips = []infer.Skip{}
	}
	return a.result(map[string]any{"instance": c.s.inst.Name, "files": files, "skipped": skips, "guesses": guesses}, func(w io.Writer) {
		if len(files) == 0 {
			fmt.Fprintln(w, "Nothing to draft: every table and topic already has a factory, or there are none.")
		}
		for _, f := range files {
			verb := "Wrote"
			if !f.Written {
				verb = "Kept"
			}
			fmt.Fprintf(w, "%s %s (from %s): %s\n", verb, f.File, f.From, strings.Join(f.Factories, ", "))
			if f.Kept != "" {
				fmt.Fprintf(w, "  %s\n", f.Kept)
			}
		}
		if len(guesses) > 0 {
			fmt.Fprintf(w, "%d guesses to check:\n", len(guesses))
			for _, g := range guesses {
				fmt.Fprintf(w, "  %s.%s: %s\n", g.Factory, g.Field, g.Guess)
			}
		}
		for _, s := range skips {
			fmt.Fprintf(w, "Skipped %s: %s\n", s.Store, s.Why)
		}
	})
}

// tableOf gives a store's last word: campaigns for db.console.campaigns.
func tableOf(st string) string {
	return st[strings.LastIndexAny(st, "./")+1:]
}

// lintCmd runs envstack data lint: every factory against the live schemas.
func (a *app) lintCmd(args []string) error {
	pos, flags := splitArgs(args)
	if len(pos) > 0 {
		return badInput("run envstack data lint", "data lint takes no arguments, got %q", pos[0])
	}
	ctx, stop := signalContext()
	defer stop()
	c, _, err := a.attach(ctx, "data lint", flags)
	if err != nil {
		return err
	}
	c.unlock() // lint changes nothing
	if err := healthyDeps(c); err != nil {
		return err
	}
	lib, err := loadFactories(c.s.inst.Dir)
	if err != nil {
		return err
	}
	comps := components(c.real)
	res, err := infer.Lint(lib, func(name string) (*store.Schema, error) { return schemaOf(ctx, comps, name) })
	if err != nil {
		return storeError(err, c.s.inst.Name)
	}
	if len(res.Problems) > 0 {
		ce := &cliError{Code: exitBadInput, Message: fmt.Sprintf("the factories have %d problems against the live schemas; the first: %s", len(res.Problems), res.Problems[0]),
			Fix: "fix each problem, then run envstack data lint again"}
		if len(res.Problems) == 1 {
			ce.Message = "the factories have a problem against the live schemas: " + res.Problems[0].String()
		}
		for _, p := range res.Problems {
			ce.Problems = append(ce.Problems, stackfile.Problem{File: p.File, Path: p.Path, Message: p.Message, Fix: p.Fix})
		}
		return ce
	}
	return a.result(map[string]any{"instance": c.s.inst.Name, "problems": res.Problems, "checked": res.Checked, "skipped": res.Skipped}, func(w io.Writer) {
		fmt.Fprintf(w, "No problems: %d factories match the live schemas.\n", len(res.Checked))
		for _, s := range res.Skipped {
			fmt.Fprintf(w, "Not checked %s: %s\n", s.Store, s.Why)
		}
	})
}

func schemaOf(ctx context.Context, comps []store.Component, name string) (*store.Schema, error) {
	st, err := store.Open(ctx, comps, name)
	if err != nil {
		return nil, err
	}
	sc, err := st.Schema(ctx)
	var nf *store.NotFoundError
	if st.Kind() == "pulsar" && errors.As(err, &nf) {
		// Insert makes a topic on first use, so a missing one isn't stale.
		return &store.Schema{Store: name, Kind: "pulsar", Note: "the topic isn't made yet; it is made on the first insert"}, nil
	}
	return sc, err
}

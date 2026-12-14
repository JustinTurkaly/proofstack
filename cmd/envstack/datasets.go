package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/dataset"
	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/points"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

const (
	// datasetFile says which dataset the instance's data came from, and
	// its outputs, which join the vars file.
	datasetFile = "dataset.json"
	// basePoint is the data as up first left it, before any dataset; a
	// load starts from it.
	basePoint = "base"
	// pointRecords, in a point's folder, are the records written to
	// stores a point can't copy (Aerospike, Pulsar). A restore clears
	// those stores and writes them again.
	pointRecords = "records.json"
	// pointState, in a point's folder, is the factory state at the save.
	pointState = "factory-state.json"
)

// loaded is what datasetFile holds, and what data load prints.
type loaded struct {
	Instance string                  `json:"instance"`
	Dataset  string                  `json:"dataset"`
	Datasets []string                `json:"datasets"`
	Seed     uint64                  `json:"seed"`
	Now      string                  `json:"now"`
	Keys     map[string]any          `json:"keys"`
	Outputs  map[string]string       `json:"outputs"`
	Written  int                     `json:"written"`
	Reset    *health.Reset           `json:"reset,omitempty"`
	Services []*health.Part          `json:"services,omitempty"`
	Records  map[string]store.Record `json:"-"`
}

// rewrite is one record to write again on a restore.
type rewrite struct {
	Store  string       `json:"store"`
	Record store.Record `json:"record"`
}

func loadDatasets(dir string, lib factory.Library) (dataset.Library, error) {
	dl, err := dataset.Load(dir, lib)
	var fe *factory.Error
	if errors.As(err, &fe) {
		ce := &cliError{Code: exitBadInput, Message: fe.Error(), Fix: "fix each problem; envstack schema dataset shows the shape"}
		for _, p := range fe.Problems {
			ce.Problems = append(ce.Problems, stackfile.Problem{File: p.File, Path: p.Path, Message: p.Message, Fix: p.Fix})
		}
		return nil, ce
	}
	return dl, err
}

type datasetInfo struct {
	Name        string   `json:"name"`
	Include     []string `json:"include"`
	Records     []string `json:"records"`
	Outputs     []string `json:"outputs"`
	File        string   `json:"file"`
	Description string   `json:"description,omitempty"`
}

// datasetsCmd lists the datasets; it needs no running instance.
func (a *app) datasetsCmd(args []string) error {
	fs := newFlags("data datasets")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	if _, err := a.flags(fs, args); err != nil {
		return err
	}
	dir, err := stackDir(*file)
	if err != nil {
		return err
	}
	lib, err := loadFactories(dir)
	if err != nil {
		return err
	}
	dl, err := loadDatasets(dir, lib)
	if err != nil {
		return err
	}
	list := []datasetInfo{}
	for _, n := range dl.Names() {
		d := dl[n]
		di := datasetInfo{Name: n, Include: nonNil(d.Include), Records: []string{}, Outputs: keysOf(d.Outputs), File: d.File, Description: d.Description}
		for _, e := range d.Make {
			di.Records = append(di.Records, e.Name)
		}
		list = append(list, di)
	}
	return a.result(map[string]any{"datasets": list}, func(w io.Writer) {
		if len(list) == 0 {
			fmt.Fprintln(w, "No datasets yet: add YAML files under "+dataset.Dir+"; envstack schema dataset shows the shape.")
		}
		for _, d := range list {
			line := fmt.Sprintf("%-24s %s", d.Name, strings.Join(d.Records, ", "))
			if len(d.Include) > 0 {
				line += "  include: " + strings.Join(d.Include, ", ")
			}
			fmt.Fprintln(w, line)
		}
	})
}

// loadCmd runs envstack data load NAME.
func (a *app) loadCmd(args []string) error {
	fs := newFlags("data load")
	seedFlag := fs.String("seed", "", "make the same records as an earlier load with this seed")
	nowFlag := fs.String("now", "", "the time now: and today: use (RFC 3339 or a date)")
	var rest []string
	var name string
	for i := 0; i < len(args); i++ {
		x := args[i]
		switch {
		case x == "--seed" || x == "-seed" || x == "--now" || x == "-now":
			if i+1 >= len(args) {
				return badInput("write "+x+" VALUE", "%s needs a value", x)
			}
			if strings.HasSuffix(x, "seed") {
				*seedFlag = args[i+1]
			} else {
				*nowFlag = args[i+1]
			}
			i++
		case strings.HasPrefix(x, "--seed=") || strings.HasPrefix(x, "--now="):
			k, v, _ := strings.Cut(x, "=")
			if k == "--seed" {
				*seedFlag = v
			} else {
				*nowFlag = v
			}
		case name == "" && !strings.HasPrefix(x, "-") && (len(rest) == 0 || !needsValue(rest[len(rest)-1])):
			name = x
		default:
			rest = append(rest, x)
		}
	}
	if name == "" {
		return badInput("name the dataset: envstack data load NAME; envstack data datasets lists them", "data load needs a dataset")
	}
	var seed *uint64
	if *seedFlag != "" {
		var n uint64
		if _, err := fmt.Sscan(*seedFlag, &n); err != nil {
			return badInput("write --seed 42", "--seed %q isn't a whole number", *seedFlag)
		}
		seed = &n
	}

	ctx, stop := signalContext()
	defer stop()
	c, pos, err := a.attach(ctx, "data load", rest)
	if err != nil {
		return err
	}
	defer c.unlock()
	if len(pos) > 0 {
		return badInput("run envstack data load NAME", "data load takes one dataset, and %q is another argument", pos[0])
	}
	s := c.s
	if !s.depsOK() {
		return &cliError{Code: exitUnhealthy, Message: "nothing was loaded, because " + s.firstFailed() + " isn't healthy",
			Fix: "run envstack health --instance " + s.inst.Name + " to see how to fix it"}
	}
	doc, err := s.loadDataset(ctx, c.real, name, seed, *nowFlag)
	if err != nil {
		return err
	}
	// Restoring and saving closed the services' connections: check each
	// opened a new one.
	healthy := true
	for i, sv := range c.real.Services {
		p := s.serviceCheck(ctx, sv, c.shown.Services[i])
		doc.Services = append(doc.Services, p)
		if p.State != health.Healthy && p.State != health.Stubbed {
			healthy = false
		}
	}
	if err := s.writeVars(c.real); err != nil {
		return err
	}
	err = a.result(doc, func(w io.Writer) {
		fmt.Fprintf(w, "Loaded %s into instance %s: %d record(s), seed %d.\n", doc.Dataset, doc.Instance, doc.Written, doc.Seed)
		for _, k := range keysOf(doc.Keys) {
			b, _ := json.Marshal(doc.Keys[k])
			fmt.Fprintf(w, "  %-20s %s\n", k, b)
		}
		if len(doc.Outputs) > 0 {
			fmt.Fprintf(w, "Outputs in %s: %s\n", s.inst.Rel("vars.env"), strings.Join(keysOf(doc.Outputs), ", "))
		}
		printReset(w, doc.Reset)
		for _, p := range doc.Services {
			if p.State != health.Healthy && p.State != health.Stubbed {
				fmt.Fprintf(w, "  %s is %s after the load: %s\n", p.Name, p.State, p.Actual)
			}
		}
	})
	if err != nil {
		return err
	}
	if !healthy {
		return errUnhealthy
	}
	return nil
}

// loadDataset goes back to the base point, loads the dataset with fresh
// factory state, and saves the result as the reset point.
func (s *starter) loadDataset(ctx context.Context, real *stackfile.Plan, name string, seedp *uint64, nowFlag string) (*loaded, error) {
	inst := s.inst
	lib, err := loadFactories(inst.Dir)
	if err != nil {
		return nil, err
	}
	dl, err := loadDatasets(inst.Dir, lib)
	if err != nil {
		return nil, err
	}
	if _, ok := dl[name]; !ok {
		fix := "envstack data datasets lists them"
		if len(dl) == 0 {
			fix = "add one under " + dataset.Dir + "; envstack schema dataset shows the shape"
		}
		return nil, badInput(fix, "there is no dataset %s", name)
	}
	plan, err := dl.Plan(name)
	if err != nil {
		return nil, badInput("fix the includes; envstack data datasets lists them", "%v", err)
	}
	seed := rand.Uint64() >> 11
	if seedp != nil {
		seed = *seedp
	}
	now, err := makeNow(nowFlag, seedp != nil)
	if err != nil {
		return nil, err
	}

	// Start from the data as up left it.
	stores := storesOf(real)
	comps := components(real)
	dir := inst.Path()
	var r *health.Reset
	if points.Exists(dir, basePoint) {
		r, err = points.Restore(ctx, dir, basePoint, stores)
		if err == nil && !r.Failed() {
			err = rewriteStores(ctx, comps, dir, basePoint, r)
		}
	} else {
		r, err = points.Save(ctx, dir, basePoint, stores)
		if err == nil && !r.Failed() {
			err = writeJSON(filepath.Join(points.Dir(dir, basePoint), pointRecords), []rewrite{})
		}
	}
	if err != nil {
		return nil, err
	}
	if r.Failed() {
		return nil, &cliError{Code: exitUnhealthy, Message: "couldn't go back to the data up started with, so nothing was loaded",
			Fix: "see the reset section of envstack health; envstack down and up starts fresh"}
	}

	st := &factory.State{}
	m := factory.New(lib, func(ctx context.Context, n string) (store.Store, error) { return store.Open(ctx, comps, n) },
		inst.Dir, seed, now, st)
	res, err := dataset.Run(ctx, m, plan)
	_ = saveState(inst.Path(recordsFile), st)
	if err != nil {
		ce := makeError(err, inst.Name, len(m.Written))
		if e, ok := ce.(*cliError); ok {
			e.Fix += "; the stores keep what went in until envstack data load or reset"
		}
		_ = inst.Remove(datasetFile)
		return nil, ce
	}

	doc := &loaded{Instance: inst.Name, Dataset: name, Datasets: res.Datasets, Seed: seed, Now: now.Format(time.RFC3339),
		Keys: map[string]any{}, Outputs: res.Outputs, Written: len(m.Written), Records: res.Records}
	byName := map[string]string{}
	for _, d := range plan {
		for _, e := range d.Make {
			byName[e.Name] = e.Factory
			for i := 1; i <= e.Count; i++ {
				byName[fmt.Sprintf("%s_%d", e.Name, i)] = e.Factory
			}
		}
	}
	for n, rec := range res.Records {
		key := lib[byName[n]].Key
		if key == "" {
			key = "id"
		}
		doc.Keys[n] = rec[key]
	}

	// Save the loaded data as the reset point, with what a restore has to
	// write again.
	save, err := points.Save(ctx, dir, points.Default, stores)
	if err != nil {
		return nil, err
	}
	doc.Reset = save
	if save.Failed() {
		// Part of the point may be the new data, so drop what says which
		// dataset it holds and what to write again.
		_ = inst.Remove(datasetFile)
		_ = os.Remove(filepath.Join(points.Dir(dir, points.Default), pointRecords))
		_ = os.Remove(filepath.Join(points.Dir(dir, points.Default), pointState))
		return nil, &cliError{Code: exitUnhealthy, Message: "the dataset went in, but the reset point wasn't saved, so reset may not bring all of it back",
			Fix: "see the reset section of the report, then run envstack data load " + name + " again"}
	}
	kinds := map[string]string{}
	for _, x := range stores {
		kinds[x.Name] = x.Kind()
	}
	again := []rewrite{}
	for _, w := range m.Written {
		dep, _, _ := strings.Cut(w.Store, ".")
		if k := kinds[dep]; k == "aerospike" || k == "pulsar" {
			again = append(again, rewrite{Store: w.Store, Record: w.Sent})
		}
	}
	pd := points.Dir(dir, points.Default)
	if err := writeJSON(filepath.Join(pd, pointRecords), again); err != nil {
		return nil, err
	}
	if err := copyFile(inst.Path(recordsFile), filepath.Join(pd, pointState)); err != nil {
		return nil, err
	}
	if err := writeJSON(inst.Path(datasetFile), doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// rewriteStores clears the Aerospike and Pulsar stores of a point that
// keeps records for them, and writes the records again. A point without
// that file leaves them as they are.
func rewriteStores(ctx context.Context, comps []store.Component, dir, point string, r *health.Reset) error {
	b, err := os.ReadFile(filepath.Join(points.Dir(dir, point), pointRecords))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var recs []rewrite
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&recs); err != nil {
		return fmt.Errorf("point %s: %s is unreadable: %w", point, pointRecords, err)
	}
	var list []*store.Info
	for _, st := range r.Stores {
		if st.State != "not_reset" || (st.Kind != "aerospike" && st.Kind != "pulsar") {
			continue
		}
		if list == nil {
			if list, err = store.List(ctx, comps); err != nil {
				st.State, st.Detail = "failed", err.Error()
				continue
			}
		}
		cleared, wrote := 0, 0
		var failed error
		for _, info := range list {
			if dep, _, _ := strings.Cut(info.Name, "."); dep != st.Name {
				continue
			}
			x, err := store.Open(ctx, comps, info.Name)
			if err == nil {
				err = x.Clear(ctx)
			}
			if err != nil {
				failed = fmt.Errorf("clearing %s: %w", info.Name, err)
				break
			}
			cleared++
		}
		for _, rw := range recs {
			if failed != nil {
				break
			}
			if dep, _, _ := strings.Cut(rw.Store, "."); dep != st.Name {
				continue
			}
			x, err := store.Open(ctx, comps, rw.Store)
			if err == nil {
				_, err = x.Insert(ctx, rw.Record)
			}
			if err != nil {
				failed = fmt.Errorf("writing to %s again: %w", rw.Store, err)
				break
			}
			wrote++
		}
		if failed != nil {
			st.State, st.Detail, st.Fix = "failed", failed.Error(), "check that "+st.Name+" is healthy, then run envstack reset again"
			continue
		}
		st.State = "restored"
		st.Detail = fmt.Sprintf("cleared %s and wrote %s again", plural(cleared, "store"), plural(wrote, "record"))
		if st.Kind == "pulsar" {
			// Clearing a topic moves every subscription past what was there;
			// a reader starting from the earliest message still sees it.
			st.Detail += "; subscriptions see only those"
		}
	}
	return nil
}

// restoreState puts back the factory state a point saved, or starts it
// over when the point saved none.
func restoreState(inst *instance.Instance, point string) error {
	src := filepath.Join(points.Dir(inst.Path(), point), pointState)
	if _, err := os.Stat(src); err != nil {
		return inst.Remove(recordsFile)
	}
	return copyFile(src, inst.Path(recordsFile))
}

// savePointExtras saves what a point keeps beside the stores: the factory
// state, and no records to write again, since a snapshot can't read them
// back.
func savePointExtras(inst *instance.Instance, point string, emptyRewrite bool) error {
	pd := points.Dir(inst.Path(), point)
	_ = os.Remove(filepath.Join(pd, pointRecords))
	if emptyRewrite {
		if err := writeJSON(filepath.Join(pd, pointRecords), []rewrite{}); err != nil {
			return err
		}
	}
	_ = os.Remove(filepath.Join(pd, pointState))
	if _, err := os.Stat(inst.Path(recordsFile)); err == nil {
		return copyFile(inst.Path(recordsFile), filepath.Join(pd, pointState))
	}
	return nil
}

// datasetOutputs are the outputs of the dataset loaded into the instance.
func datasetOutputs(inst *instance.Instance) map[string]string {
	b, err := os.ReadFile(inst.Path(datasetFile))
	if err != nil {
		return nil
	}
	var d loaded
	if json.Unmarshal(b, &d) != nil {
		return nil
	}
	return d.Outputs
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o600)
}

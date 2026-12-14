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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// recordsFile keeps the factory state between makes: records made with
// --as, for ${NAME.FIELD}, and the sequences. A restore or reset forgets it.
const recordsFile = "factory-state.json"

// makeOpts are data make's own flags; the rest go to attach.
type makeOpts struct {
	set   map[string]any
	count int
	as    string
	seed  *uint64
	now   string
	rest  []string
}

func parseMakeOpts(args []string) (*makeOpts, error) {
	o := &makeOpts{set: map[string]any{}, count: 1}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || a == "-" {
			o.rest = append(o.rest, a)
			continue
		}
		switch name {
		case "set", "count", "as", "seed", "now":
		default:
			o.rest = append(o.rest, a)
			if needsValue(a) && i+1 < len(args) && !hasVal {
				i++
				o.rest = append(o.rest, args[i])
			}
			continue
		}
		if !hasVal {
			if i+1 >= len(args) {
				return nil, badInput("give --"+name+" a value", "--%s needs a value", name)
			}
			i++
			val = args[i]
		}
		switch name {
		case "set":
			k, v, ok := strings.Cut(val, "=")
			if !ok || k == "" {
				return nil, badInput(`write --set FIELD=VALUE, like --set status=paused or --set 'advertiser_id=${acme.id}'`, "--set %q has no =", val)
			}
			o.set[k] = setValue(v)
		case "count":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > 10000 {
				return nil, badInput("use a whole number from 1 to 10000", "--count %q isn't a count", val)
			}
			o.count = n
		case "as":
			if !validName(val) {
				return nil, badInput("name it like acme or spring_campaign", "--as %q isn't a name", val)
			}
			o.as = val
		case "seed":
			n, err := strconv.ParseUint(val, 10, 64)
			if err != nil {
				return nil, badInput("use a whole number, like --seed 42", "--seed %q isn't a number", val)
			}
			o.seed = &n
		case "now":
			o.now = val
		}
	}
	if o.as != "" && o.count > 1 {
		return nil, badInput("make them one at a time, each with its own --as", "--as keeps one record, and --count makes %d", o.count)
	}
	return o, nil
}

// setValue reads a --set value as JSON when it is (42, true, ["a"]),
// otherwise as text.
func setValue(v string) any {
	var x any
	d := json.NewDecoder(strings.NewReader(v))
	d.UseNumber()
	if d.Decode(&x) == nil && !d.More() {
		if _, isStr := x.(string); !isStr || strings.HasPrefix(strings.TrimSpace(v), `"`) {
			return x
		}
	}
	return v
}

func validName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// loadFactories reads the factories next to the stack file, as a CLI
// error listing every problem.
func loadFactories(dir string) (factory.Library, error) {
	lib, err := factory.Load(dir)
	var fe *factory.Error
	if errors.As(err, &fe) {
		ce := &cliError{Code: exitBadInput, Message: fe.Error(), Fix: "fix each problem; envstack schema factory shows the shape"}
		for _, p := range fe.Problems {
			ce.Problems = append(ce.Problems, stackfile.Problem{File: p.File, Path: p.Path, Message: p.Message, Fix: p.Fix})
		}
		return nil, ce
	}
	return lib, err
}

type factoryInfo struct {
	Name        string   `json:"name"`
	Store       string   `json:"store"`
	Via         string   `json:"via,omitempty"`
	Traits      []string `json:"traits"`
	Fields      []string `json:"fields"`
	File        string   `json:"file"`
	Description string   `json:"description,omitempty"`
}

// factoriesCmd lists the factories; it needs no running instance.
func (a *app) factoriesCmd(args []string) error {
	fs := newFlags("data factories")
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
	list := []factoryInfo{}
	for _, n := range lib.Names() {
		f := lib[n]
		fi := factoryInfo{Name: n, Store: f.Store, Via: f.Via, Traits: keysOf(f.Traits), Fields: keysOf(f.Fields), File: f.File, Description: f.Description}
		list = append(list, fi)
	}
	return a.result(map[string]any{"factories": list}, func(w io.Writer) {
		if len(list) == 0 {
			fmt.Fprintln(w, "No factories yet: add YAML files under "+factory.Dir+"; envstack schema factory shows the shape.")
		}
		for _, f := range list {
			line := fmt.Sprintf("%-24s %s", f.Name, f.Store)
			if len(f.Traits) > 0 {
				line += "  traits: " + strings.Join(f.Traits, ", ")
			}
			fmt.Fprintln(w, line)
		}
	})
}

func keysOf[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// stackDir is the folder of the stack file, where envstack/factories is.
func stackDir(file string) (string, error) { return filepath.Abs(filepath.Dir(file)) }

// makeCmd runs envstack data make FACTORY[:TRAIT,...] [TRAIT...] against an
// instance that is up.
func (a *app) makeCmd(args []string) error {
	o, err := parseMakeOpts(args)
	if err != nil {
		return err
	}
	pos, flags := splitArgs(o.rest)
	if len(pos) == 0 {
		return badInput("run envstack data make FACTORY [TRAIT...]; envstack data factories lists them", "data make needs a factory")
	}
	name, traitList, _ := strings.Cut(pos[0], ":")
	var traits []string
	if traitList != "" {
		traits = strings.Split(traitList, ",")
	}
	traits = append(traits, pos[1:]...)

	ctx, stop := signalContext()
	defer stop()
	c, _, err := a.attach(ctx, "data make", flags)
	if err != nil {
		return err
	}
	defer c.unlock()
	inst := c.s.inst
	lib, err := loadFactories(inst.Dir)
	if err != nil {
		return err
	}
	if _, ok := lib[name]; !ok {
		return badInput("envstack data factories lists them", "there is no factory %s", name)
	}
	for _, d := range c.s.report.Dependencies {
		if d.State != health.Healthy {
			why := d.Actual
			if why == "" {
				why = d.State
			}
			return storeError(&store.UnreachableError{Store: d.Name, Err: fmt.Errorf("%s isn't healthy (%s)", d.Name, why)}, inst.Name)
		}
	}

	seed := rand.Uint64() >> 11 // fits a JSON number exactly
	if o.seed != nil {
		seed = *o.seed
	}
	now, err := makeNow(o.now, o.seed != nil)
	if err != nil {
		return err
	}
	comps := components(c.real)
	st := &factory.State{}
	if b, err := os.ReadFile(inst.Path(recordsFile)); err == nil {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if err := d.Decode(st); err != nil {
			return &cliError{Code: exitBadInput, Message: fmt.Sprintf("%s isn't valid: %v", inst.Path(recordsFile), err),
				Fix: "envstack reset puts the instance back and starts the factory state over"}
		}
	}
	m := factory.New(lib, func(ctx context.Context, n string) (store.Store, error) { return store.Open(ctx, comps, n) },
		inst.Dir, seed, now, st)
	// Values passed with --set are made like the factory's own, so they
	// can use ${acme.id}.
	var made []store.Record
	for i := 0; i < o.count; i++ {
		rec, err := m.Make(ctx, name, traits, o.set)
		if err != nil {
			// Keep the sequences, so the next make doesn't reuse a value
			// that went in.
			_ = saveState(inst.Path(recordsFile), st)
			return makeError(err, inst.Name, len(made))
		}
		made = append(made, rec)
	}
	if o.as != "" {
		st.Named[o.as] = made[0]
	}
	if err := saveState(inst.Path(recordsFile), st); err != nil {
		return err
	}
	doc := map[string]any{"instance": inst.Name, "factory": name, "traits": nonNil(traits),
		"seed": seed, "now": now.Format(time.RFC3339), "written": m.Written}
	if o.as != "" {
		doc["as"] = o.as
	}
	if o.count == 1 {
		doc["record"] = made[0]
	} else {
		doc["records"] = made
	}
	return a.result(doc, func(w io.Writer) {
		for _, r := range made {
			b, _ := json.Marshal(r)
			fmt.Fprintln(w, string(b))
		}
		counts := map[string]int{}
		for _, x := range m.Written {
			counts[x.Store]++
		}
		var parts []string
		for _, s := range keysOf(counts) {
			parts = append(parts, fmt.Sprintf("%s %d", s, counts[s]))
		}
		fmt.Fprintf(w, "Wrote %d record(s): %s. Seed %d.\n", len(m.Written), strings.Join(parts, ", "), seed)
	})
}

func saveState(path string, st *factory.State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// makeNow is what now: and today: mean. With a seed and no --now, it is
// the start of today, so the same seed makes the same rows all day.
func makeNow(flag string, seeded bool) (time.Time, error) {
	if flag != "" {
		for _, layout := range []string{time.RFC3339, "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, flag, time.Local); err == nil {
				return t, nil
			}
		}
		return time.Time{}, badInput("write --now 2026-12-14 or --now 2026-12-14T09:00:00Z", "--now %q isn't a date or time", flag)
	}
	now := time.Now()
	if seeded {
		y, mo, d := now.Date()
		return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC), nil
	}
	return now.Truncate(time.Second), nil
}

// makeError keeps a store's exit code and fix, and says how many records
// went in before the failure.
func makeError(err error, inst string, done int) error {
	var un *store.UnreachableError
	var re *store.RefusedError
	var nf *store.NotFoundError
	var us *store.UnsupportedError
	var se *factory.StoreError
	if errors.As(err, &se) || errors.As(err, &un) || errors.As(err, &re) || errors.As(err, &nf) || errors.As(err, &us) {
		ce := storeError(err, inst)
		if e, ok := ce.(*cliError); ok {
			e.Message = err.Error()
			if done > 0 {
				e.Message += fmt.Sprintf(" (the first %d went in)", done)
			}
		}
		return ce
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return badInput("fix the factory or the values passed with --set; envstack data factories lists the factories", "%s", err.Error())
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// components lists the parts of an instance that can hold data, with
// their real addresses.
func components(real *stackfile.Plan) []store.Component {
	var out []store.Component
	for _, d := range real.Dependencies {
		if (d.Mode == stackfile.Real || d.Mode == stackfile.Mock) && d.URL != "" {
			out = append(out, store.Component{Name: d.Name, Mode: d.Mode, Dep: true, URL: d.URL, Ports: d.Ports})
		}
	}
	for _, sv := range real.Services {
		if (sv.Mode == stackfile.Real || sv.Mode == stackfile.Mock) && sv.URL != "" {
			out = append(out, store.Component{Name: sv.Name, Mode: sv.Mode, URL: sv.URL})
		}
	}
	return out
}

// splitArgs separates the positional arguments from the flags, which may
// come in any order.
func splitArgs(args []string) (pos, flags []string) {
	for _, x := range args {
		if len(x) > 0 && x[0] != '-' || x == "-" {
			if len(flags) == 0 || !needsValue(flags[len(flags)-1]) {
				pos = append(pos, x)
				continue
			}
		}
		flags = append(flags, x)
	}
	return pos, flags
}

// storeCmd runs data stores, data schema STORE, data insert STORE RECORD
// and data clear STORE against an instance that is up.
func (a *app) storeCmd(sub string, args []string) error {
	pos, flags := splitArgs(args)
	want := map[string]int{"stores": 0, "schema": 1, "clear": 1, "insert": 2}[sub]
	usage := map[string]string{"stores": "envstack data stores", "schema": "envstack data schema STORE",
		"clear": "envstack data clear STORE", "insert": "envstack data insert STORE RECORD (JSON, or - to read it from stdin)"}[sub]
	if len(pos) != want {
		return badInput("run "+usage+"; envstack data stores lists the stores", "data %s takes %d argument(s), got %d", sub, want, len(pos))
	}
	var recs []store.Record
	single := true
	if sub == "insert" {
		raw := []byte(pos[1])
		if pos[1] == "-" {
			b, err := io.ReadAll(io.LimitReader(os.Stdin, 16<<20))
			if err != nil {
				return err
			}
			raw = b
		}
		var err error
		if recs, single, err = parseRecords(raw); err != nil {
			return badInput(`pass one JSON object, like '{"name":"Acme"}', or a JSON list of them`, "the record isn't valid: %v", err)
		}
	}
	ctx, stop := signalContext()
	defer stop()
	c, _, err := a.attach(ctx, "data "+sub, flags)
	if err != nil {
		return err
	}
	c.unlock() // stores don't change the instance's own files
	comps := components(c.real)
	inst := c.s.inst.Name
	// A store on a dependency that isn't healthy can't be reached; say
	// so, and which part, before trying it.
	part := ""
	if len(pos) > 0 {
		part, _, _ = strings.Cut(pos[0], ".")
	}
	for _, d := range c.s.report.Dependencies {
		if d.State == health.Healthy || (sub != "stores" && d.Name != part) {
			continue
		}
		why := d.Actual
		if why == "" {
			why = d.State
		}
		return storeError(&store.UnreachableError{Store: d.Name, Err: fmt.Errorf("%s isn't healthy (%s)", d.Name, why)}, inst)
	}

	if sub == "stores" {
		list, err := store.List(ctx, comps)
		if err != nil {
			return storeError(err, inst)
		}
		return a.result(map[string]any{"instance": inst, "stores": list}, func(w io.Writer) {
			if len(list) == 0 {
				fmt.Fprintln(w, "No stores: the stack has no Postgres, Redis, mock or service envstack can write to.")
			}
			for _, s := range list {
				fmt.Fprintf(w, "%-40s %s\n", s.Name, s.Kind)
			}
		})
	}
	st, err := store.Open(ctx, comps, pos[0])
	if err != nil {
		return storeError(err, inst)
	}
	switch sub {
	case "schema":
		sc, err := st.Schema(ctx)
		if err != nil {
			return storeError(err, inst)
		}
		return a.result(sc, func(w io.Writer) { printSchema(w, sc) })
	case "clear":
		if err := st.Clear(ctx); err != nil {
			return storeError(err, inst)
		}
		return a.result(map[string]any{"store": st.Name(), "kind": st.Kind(), "cleared": true}, func(w io.Writer) {
			fmt.Fprintf(w, "Cleared %s.\n", st.Name())
		})
	}
	var out []store.Record
	for i, r := range recs {
		got, err := st.Insert(ctx, r)
		if err != nil {
			if len(recs) > 1 {
				var re *store.RefusedError
				if errors.As(err, &re) {
					re.Err = fmt.Errorf("record %d (the first %d went in): %w", i+1, i, re.Err)
				}
			}
			return storeError(err, inst)
		}
		out = append(out, got)
	}
	doc := map[string]any{"store": st.Name(), "kind": st.Kind()}
	if single {
		doc["record"] = out[0]
	} else {
		doc["records"] = out
	}
	return a.result(doc, func(w io.Writer) {
		for _, r := range out {
			b, _ := json.Marshal(r)
			fmt.Fprintln(w, string(b))
		}
	})
}

// parseRecords reads one JSON object or a list of them.
func parseRecords(raw []byte) ([]store.Record, bool, error) {
	raw = bytes.TrimSpace(raw)
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber() // big ids stay exact
	if len(raw) > 0 && raw[0] == '[' {
		var list []store.Record
		if err := d.Decode(&list); err != nil {
			return nil, false, err
		}
		if len(list) == 0 {
			return nil, false, errors.New("the list is empty")
		}
		for i, r := range list {
			if r == nil {
				return nil, false, fmt.Errorf("item %d isn't an object", i+1)
			}
		}
		return list, false, nil
	}
	var r store.Record
	if err := d.Decode(&r); err != nil {
		return nil, true, err
	}
	if r == nil {
		return nil, true, errors.New("it isn't an object")
	}
	return []store.Record{r}, true, nil
}

// storeError gives each store failure its exit code and fix.
func storeError(err error, inst string) error {
	var un *store.UnreachableError
	var re *store.RefusedError
	var nf *store.NotFoundError
	var us *store.UnsupportedError
	switch {
	case errors.As(err, &un):
		return &cliError{Code: exitUnhealthy, Message: err.Error(),
			Fix: "run envstack health --instance " + inst + " to see which part is down and how to fix it"}
	case errors.As(err, &re):
		return &cliError{Code: exitBadInput, Message: err.Error(),
			Fix: "change the record; envstack data schema " + re.Store + " shows its fields, keys and references"}
	case errors.As(err, &us):
		return &cliError{Code: exitBadInput, Message: err.Error()}
	case errors.As(err, &nf):
		return &cliError{Code: exitBadInput, Message: err.Error(), Fix: "envstack data stores --instance " + inst + " lists the stores"}
	case errors.Is(err, context.Canceled):
		return err
	}
	return &cliError{Code: exitUnhealthy, Message: err.Error(), Fix: "run envstack health --instance " + inst}
}

func printSchema(w io.Writer, sc *store.Schema) {
	fmt.Fprintf(w, "%s (%s)\n", sc.Store, sc.Kind)
	if len(sc.Key) > 0 {
		fmt.Fprintf(w, "  key: %s\n", strings.Join(sc.Key, ", "))
	}
	for _, f := range sc.Fields {
		line := "  " + f.Name + " " + f.Type
		if f.Nullable {
			line += " null"
		}
		if f.Default != "" {
			line += " default " + f.Default
		}
		if len(f.Enum) > 0 {
			line += " one of " + strings.Join(f.Enum, "|")
		}
		if f.Check != "" {
			line += " " + f.Check
		}
		fmt.Fprintln(w, line)
	}
	for _, r := range sc.References {
		fmt.Fprintf(w, "  %s -> %s (%s)\n", strings.Join(r.Fields, ", "), r.Store, strings.Join(r.To, ", "))
	}
	if sc.Note != "" {
		fmt.Fprintln(w, "  "+sc.Note)
	}
}

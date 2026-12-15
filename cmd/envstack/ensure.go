package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/points"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// ensured is what envstack ensure prints.
type ensured struct {
	Instance string `json:"instance"`
	// Started says whether ensure ran up, and Why says why (or why not).
	Started bool   `json:"started"`
	Why     string `json:"why"`
	// Data is what ensure did to the stores: loaded, reset or none.
	Data     string            `json:"data"`
	Dataset  string            `json:"dataset,omitempty"`
	Vars     map[string]string `json:"vars"`
	VarsFile string            `json:"vars_file"`
	// Environment is the shape the plan asked for, resolved.
	Environment *stackfile.Environment `json:"environment"`
	// Report is the health report up or health wrote last.
	Report *health.Report `json:"report,omitempty"`
	// Unhealthy names the parts and surfaces that failed, when any did.
	Unhealthy []string `json:"unhealthy,omitempty"`
	// Record is what a run needs to say what it ran against.
	Record *envRecord `json:"record,omitempty"`
}

// ensure runs envstack ensure --requires FILE|JSON: it makes the instance
// match a plan's requires block. It starts what isn't running in the
// asked shape, resets to the dataset (loading it when the instance has
// another or none), and prints the vars.
func (a *app) ensure(args []string) error {
	fs := newFlags("ensure")
	file := fs.String("file", defaultFile(), "the stack file")
	instName := fs.String("instance", defaultInstance(), "the instance name, or auto to name it after the git worktree")
	req := fs.String("requires", "", "a plan's requires block: a YAML or JSON file, or the JSON itself")
	wait := fs.Duration("wait", 5*time.Minute, "how long Compose may take to make the dependencies ready")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("ensure takes flags only; run envstack ensure -h", "ensure doesn't take %q", pos[0])
	}
	if *req == "" {
		return badInput("pass --requires with a plan's requires block, like --requires '{\"under_test\":[\"console\"]}'", "ensure needs --requires")
	}
	reqFile := *req
	if strings.HasPrefix(strings.TrimSpace(*req), "{") {
		tmp, err := os.CreateTemp("", "envstack-requires-*.json")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		if _, err := tmp.WriteString(*req); err != nil {
			tmp.Close()
			return err
		}
		tmp.Close()
		reqFile = tmp.Name()
	}
	if *instName, err = instanceName(*instName, *file); err != nil {
		return err
	}
	if *wait <= 0 {
		return badInput("use a positive duration, like --wait 5m", "--wait %s isn't a usable time", *wait)
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	r, err := stackfile.RequiresFile(reqFile)
	if err != nil {
		return &cliError{Code: exitBadInput, Message: strings.ReplaceAll(err.Error(), reqFile, "the requires block"),
			Fix: "a requires block has under_test (service names or all) and optional modes, dataset and surfaces; envstack schema stack shows it under $defs.requires"}
	}
	source := "requires " + *req
	if reqFile != *req {
		source = "a plan's requires block"
	}
	env, err := f.Resolve(r, source)
	if err != nil {
		return err
	}
	inst := instance.New(f.Dir, *instName)
	common := []string{"--file", *file, "--instance", *instName}
	// A plan that names no dataset gets the stack's default one.
	dataset := env.Dataset
	if dataset == "" && f.Data != nil {
		dataset = f.Data.Default
	}
	doc := &ensured{Instance: *instName, Environment: env, Data: "none", Dataset: dataset}

	// Is it already up in this shape, and healthy?
	st, err := inst.LoadState()
	if err != nil {
		return err
	}
	switch {
	case st == nil:
		doc.Why = "the instance isn't up"
	case !sameShape(inst, env):
		doc.Why = "the instance runs a different set of parts or modes"
	default:
		rep, err := a.sub("health", common)
		if rep.Report != nil {
			doc.Report = rep.Report
		}
		if err == nil {
			doc.Why = "already up in this shape and healthy"
		} else if errors.Is(err, errUnhealthy) {
			doc.Why = "it was up but not healthy: " + strings.Join(failing(rep.Report), ", ")
		} else {
			doc.Why = "its health couldn't be checked: " + asCLIError(err).Message
		}
	}
	if !strings.HasPrefix(doc.Why, "already up") {
		doc.Started = true
		a.progress("starting %s: %s", *instName, doc.Why)
		auto := st != nil && st.AutoPorts
		rep, err := a.subRun(func(s *app) error { return s.startStack(f, *instName, *wait, env, auto, driverAuto) })
		doc.Report = rep.Report
		if err != nil {
			return a.ensureFailed(doc, err)
		}
	}

	// The data: the dataset the plan names, loaded when another (or none)
	// is in; otherwise back to the reset point when the instance was
	// already there. A fresh up is at its reset point already.
	switch {
	case dataset != "" && loadedDataset(inst) != dataset:
		a.progress("loading dataset %s", dataset)
		rep, err := a.sub("data load", append([]string{dataset}, common...))
		if isHealth(rep.Report) {
			doc.Report = rep.Report
		}
		if err != nil {
			return a.ensureFailed(doc, err)
		}
		doc.Data = "loaded"
	case st != nil && points.Exists(inst.Path(), points.Default):
		rep, err := a.sub("reset", common)
		if isHealth(rep.Report) {
			doc.Report = rep.Report
		}
		if err != nil {
			return a.ensureFailed(doc, err)
		}
		doc.Data = "reset"
	}

	vars, err := a.sub("env", append([]string{"--format", "json"}, common...))
	if err != nil {
		return a.ensureFailed(doc, err)
	}
	doc.Vars = vars.Vars
	doc.VarsFile = inst.Path("vars.env")
	if t, err := a.target(*file, *instName, true); err == nil {
		doc.Record = record(f, inst, t.project())
	}
	return a.result(doc, func(w io.Writer) {
		verb := "Kept"
		if doc.Started {
			verb = "Started"
		}
		fmt.Fprintf(w, "%s instance %s (%s).\n", verb, doc.Instance, doc.Why)
		switch doc.Data {
		case "loaded":
			fmt.Fprintf(w, "Loaded dataset %s.\n", doc.Dataset)
		case "reset":
			fmt.Fprintln(w, "Put the stores back to the reset point.")
		}
		fmt.Fprintf(w, "Vars in %s: %s\n", inst.Rel("vars.env"), strings.Join(keysOf(doc.Vars), ", "))
	})
}

// ensureFailed prints what ensure got to, with the health report, and
// exits like the step that failed.
func (a *app) ensureFailed(doc *ensured, err error) error {
	e := asCLIError(err)
	if !e.shown && e.Code != exitUnhealthy {
		return err // a bad input or a missing tool: the usual error document
	}
	if e.shown {
		doc.Unhealthy = failing(doc.Report)
	}
	if len(doc.Unhealthy) == 0 {
		// A step that stopped on an unhealthy part (a data load or a
		// reset) says which in its own message; the report may be older.
		doc.Unhealthy = []string{e.Message}
	}
	_ = a.result(doc, func(w io.Writer) {
		fmt.Fprintf(w, "Instance %s isn't healthy: %s\n", doc.Instance, strings.Join(doc.Unhealthy, ", "))
		fmt.Fprintln(w, "Run envstack health --instance "+doc.Instance+" to see how to fix it.")
	})
	return &cliError{Code: exitUnhealthy, Message: e.Message, shown: true}
}

// subDoc is the part of a sub-command's answer ensure reads.
type subDoc struct {
	Report *health.Report
	Vars   map[string]string
}

// sub runs another envstack command in this process, keeps its JSON
// answer to itself, and returns the report or vars in it.
func (a *app) sub(cmd string, args []string) (subDoc, error) {
	return a.subRun(func(s *app) error {
		switch cmd {
		case "health":
			return s.health(args)
		case "reset":
			return s.reset(args)
		case "data load":
			return s.loadCmd(args)
		case "env":
			return s.env(args)
		}
		return fmt.Errorf("no sub-command %s", cmd)
	})
}

func (a *app) subRun(run func(s *app) error) (subDoc, error) {
	var buf bytes.Buffer
	s := &app{out: &buf, log: a.log, json: true, live: a.progressLive()}
	err := run(s)
	var out subDoc
	raw := buf.Bytes()
	var any map[string]json.RawMessage
	if json.Unmarshal(raw, &any) == nil {
		var rep health.Report
		if _, ok := any["parts"]; ok || any["dependencies"] != nil || any["services"] != nil {
			if json.Unmarshal(raw, &rep) == nil {
				out.Report = &rep
			}
		}
		if v, ok := any["vars"]; ok {
			_ = json.Unmarshal(v, &out.Vars)
		} else if _, ok := any["dependencies"]; !ok {
			// env --format json is the vars themselves.
			vars := map[string]string{}
			if json.Unmarshal(raw, &vars) == nil {
				out.Vars = vars
			}
		}
	}
	return out, err
}

// sameShape says whether the instance was started in env's shape: the
// same parts in the same modes and the same surfaces.
func sameShape(inst *instance.Instance, env *stackfile.Environment) bool {
	b, err := os.ReadFile(filepath.Join(inst.Path(), envFile))
	if err != nil {
		return false
	}
	var old stackfile.Environment
	if json.Unmarshal(b, &old) != nil {
		return false
	}
	return shapeKey(&old) == shapeKey(env)
}

func shapeKey(e *stackfile.Environment) string {
	var b strings.Builder
	for _, c := range e.Parts {
		fmt.Fprintf(&b, "%s=%s/%s;", c.Name, c.Mode, c.Stub)
	}
	fmt.Fprintf(&b, "|%s|%s", strings.Join(e.Surfaces, ","), strings.Join(e.NotNeeded, ","))
	return b.String()
}

// loadedDataset is the dataset the instance's data came from, or "".
func loadedDataset(inst *instance.Instance) string {
	b, err := os.ReadFile(inst.Path(datasetFile))
	if err != nil {
		return ""
	}
	var l loaded
	if json.Unmarshal(b, &l) != nil {
		return ""
	}
	return l.Dataset
}

// failing names every part and surface in a report that isn't healthy:
// the ones that failed, or when none did, the ones left unstarted.
func failing(r *health.Report) []string {
	if r == nil {
		return nil
	}
	var bad, waiting []string
	add := func(name, state string) {
		switch state {
		case health.Healthy, health.Completed, health.Stubbed, health.Running:
		case health.NotStarted, "not_checked":
			waiting = append(waiting, name+" ("+state+")")
		default:
			bad = append(bad, name+" ("+state+")")
		}
	}
	for _, p := range append(append([]*health.Part{}, r.Dependencies...), r.Services...) {
		add(p.Name, p.State)
	}
	for _, sf := range r.Surfaces {
		add("surface "+sf.Name, sf.State)
	}
	if len(bad) > 0 {
		return bad
	}
	return waiting
}

// isHealth says a sub-command's report is a whole health report, not a
// data load's or reset's own result that happens to list services.
func isHealth(r *health.Report) bool {
	return r != nil && r.Schema != ""
}

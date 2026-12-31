package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
)

// ensured is the part of envstack ensure's answer proofstack run reads.
type ensured struct {
	Instance    string            `json:"instance"`
	Started     bool              `json:"started"`
	Why         string            `json:"why"`
	Data        string            `json:"data"`
	Dataset     string            `json:"dataset,omitempty"`
	Vars        map[string]string `json:"vars"`
	Unhealthy   []string          `json:"unhealthy,omitempty"`
	Report      json.RawMessage   `json:"report,omitempty"`
	Environment *ensuredEnv       `json:"environment,omitempty"`
	Record      *envRecord        `json:"record,omitempty"`
}

// ensuredEnv is the part of envstack's resolved environment a run keeps.
type ensuredEnv struct {
	Source string `json:"source"`
	Parts  []struct {
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Mode   string `json:"mode"`
		Reason string `json:"reason"`
	} `json:"parts"`
}

// envRecord is what envstack ensure says a run ran against: the stack,
// the services' commit, the dependencies' images and the data's seed.
type envRecord struct {
	Stack  string `json:"stack"`
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
	Images []struct {
		Part  string `json:"part"`
		Image string `json:"image"`
		ID    string `json:"id"`
	} `json:"images"`
	Seed     *uint64 `json:"seed"`
	DataHash string  `json:"data_hash"`
}

// envUsed is what a run says about the environment one group of its
// scenarios ran in.
type envUsed struct {
	Scenarios []string       `json:"scenarios"`
	Requires  *plan.Requires `json:"requires"`
	Instance  string         `json:"instance"`
	Started   bool           `json:"started"`
	Why       string         `json:"why"`
	Data      string         `json:"data"`
	Dataset   string         `json:"dataset,omitempty"`

	// For the run's environment block: what ensure printed, and the
	// health report taken after the scenarios ran.
	doc   *ensured
	end   json.RawMessage
	endAt time.Time
}

// envUnhealthy stops a run before its first step: the environment a plan
// requires didn't come up healthy.
type envUnhealthy struct {
	scenarios []string
	doc       *ensured
	message   string
}

func (e *envUnhealthy) Error() string { return e.message }

// envGroup is the scenarios that run in one environment, in plan order.
type envGroup struct {
	req       *plan.Requires
	scenarios []string
}

// envGroups splits a plan's scenarios by the environment each needs: the
// plan's requires block with the scenario's changes laid over it. Groups
// come in the order their first scenario does.
func envGroups(p *plan.Plan) []envGroup {
	var out []envGroup
	at := map[string]int{}
	for i := range p.Scenarios {
		sc := &p.Scenarios[i]
		r := p.For(sc)
		b, _ := json.Marshal(r)
		k := string(b)
		n, ok := at[k]
		if !ok {
			n = len(out)
			at[k] = n
			out = append(out, envGroup{req: r})
		}
		out[n].scenarios = append(out[n].scenarios, sc.ID)
	}
	return out
}

// runOpts are how proofstack run reaches Envstack.
type runOpts struct {
	varsFile, commit, recordDir string
	stackFile, instance         string
	log                         io.Writer
	// ready runs once, after the first environment is up and before the
	// first test, so a replay attaches to the services ensure started.
	ready func() error
	// replay says run --replay is on: its sessions can follow one
	// environment only.
	replay bool
}

// runWithEnv runs a test folder. When its plan has a requires block and
// envstack is on PATH, it asks envstack ensure for each environment the
// scenarios need, then runs them with the vars ensure printed.
func runWithEnv(dir string, o runOpts) (*folderRun, []envUsed, error) {
	m, err := plan.ReadMeta(dir)
	if err != nil {
		return nil, nil, err
	}
	plain := func() (*folderRun, []envUsed, error) {
		if o.ready != nil {
			if err := o.ready(); err != nil {
				return nil, nil, err
			}
		}
		res, err := runFolder(dir, o.varsFile, o.commit, o.recordDir, nil)
		return res, nil, err
	}
	if m.Requires == nil && len(m.ScenarioRequires) == 0 {
		return plain()
	}
	bin, err := exec.LookPath("envstack")
	if err != nil {
		fmt.Fprintln(o.log, "proofstack: this plan has a requires block, but envstack isn't on PATH, so the tests run against what is up now")
		return plain()
	}
	format, err := folderFormat(dir)
	if err != nil {
		return nil, nil, err
	}
	b, err := testFormat(format)
	if err != nil {
		return nil, nil, err
	}
	p, err := b.Read(dir)
	if err != nil {
		return nil, nil, err
	}
	m.ApplyRequires(p) // a plugin's reader doesn't know the requires blocks
	groups := envGroups(p)
	if len(groups) == 0 {
		return plain()
	}
	if len(groups) > 1 && format != "hurl" && format != "curl" {
		return nil, nil, badInput("give every scenario the plan's environment, or emit the plan as hurl or curl",
			"scenarios in this %s folder need %d different environments, and only hurl and curl folders can run part of their scenarios", format, len(groups))
	}
	if len(groups) > 1 && o.replay {
		return nil, nil, badInput("replay one environment at a time: give the scenarios the same requires, or run them in separate folders",
			"--replay can't follow a run whose scenarios need %d different environments", len(groups))
	}

	declared := map[string]bool{}
	for _, v := range m.Vars {
		declared[v.Name] = true
	}
	// What the person set by hand beats what envstack prints: their
	// --vars file and PROOFSTACK_VAR_<name>.
	byHand := map[string]bool{}
	if o.varsFile != "" {
		kv, err := plan.ReadVarsFile(o.varsFile)
		if err != nil {
			return nil, nil, badInput("pass a vars file that exists", "%v", err)
		}
		for _, x := range kv {
			byHand[x[0]] = true
		}
	}
	var used []envUsed
	var parts []*folderRun
	var ran [][]string
	for gi, g := range groups {
		var doc *ensured
		if g.req != nil {
			doc, err = ensure(bin, g.req, o)
			if err == nil && len(doc.Unhealthy) > 0 {
				err = &envUnhealthy{scenarios: g.scenarios, doc: doc,
					message: "the environment isn't healthy: " + strings.Join(doc.Unhealthy, ", ")}
			}
		} else {
			doc = &ensured{Why: "this scenario has no requires block, so it runs against what is up now"}
		}
		if err != nil {
			if len(parts) == 0 {
				return nil, used, err
			}
			// Some scenarios ran: keep them, and mark the rest as stopped
			// by their environment rather than throwing the run away.
			var rest []string
			for _, g2 := range groups[gi:] {
				rest = append(rest, g2.scenarios...)
			}
			return stoppedRest(p, parts, ran, rest, err.Error()), used, nil
		}
		used = append(used, envUsed{Scenarios: g.scenarios, Requires: g.req, Instance: doc.Instance, Started: doc.Started, Why: doc.Why, Data: doc.Data, Dataset: doc.Dataset, doc: doc})
		if doc.Instance != "" {
			// Seed steps make their data in the instance these tests run on.
			os.Setenv("ENVSTACK_INSTANCE", doc.Instance)
		}
		vars := map[string]string{}
		for k, v := range doc.Vars {
			// Like envstack exec: the outputs the plan names, or all of
			// them when it names none.
			if len(declared) > 0 && !declared[k] || byHand[k] {
				continue
			}
			if _, set := os.LookupEnv("PROOFSTACK_VAR_" + k); set {
				continue
			}
			vars[k] = v
		}
		if gi == 0 && o.ready != nil {
			if err := o.ready(); err != nil {
				return nil, used, err
			}
		}
		runDir := dir
		if len(groups) > 1 {
			if runDir, err = partFolder(dir, p, g.scenarios); err != nil {
				return nil, used, err
			}
			defer os.RemoveAll(runDir)
		}
		if doc.Instance != "" {
			fmt.Fprintf(o.log, "proofstack: running %s in instance %s\n", strings.Join(g.scenarios, ", "), doc.Instance)
		}
		res, err := runFolder(runDir, varsFileFor(dir, o.varsFile), o.commit, o.recordDir, vars)
		if err != nil {
			return nil, used, err
		}
		if g.req != nil && doc.Instance != "" {
			// Health again, so the evidence can say if a part changed.
			last := &used[len(used)-1]
			last.end, last.endAt = healthNow(bin, doc.Instance, o)
		}
		parts = append(parts, res)
		ran = append(ran, g.scenarios)
	}
	if len(parts) == 1 {
		return parts[0], used, nil
	}
	return mergeRuns(p, parts, ran), used, nil
}

// healthNow asks envstack for the instance's health report, unhealthy or
// not. It is nil when envstack couldn't give one.
func healthNow(bin, instance string, o runOpts) (json.RawMessage, time.Time) {
	args := []string{"--json", "health", "--instance", instance}
	if o.stackFile != "" {
		args = append(args, "--file", o.stackFile)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	_ = cmd.Run()
	at := time.Now().UTC()
	if !json.Valid(out.Bytes()) {
		return nil, at
	}
	return json.RawMessage(out.Bytes()), at
}

// envBlocks turns what envstack said about each environment into the
// run's environment blocks, with secrets in the health reports masked.
func envBlocks(used []envUsed, mask *run.Masker) []run.Environment {
	var out []run.Environment
	for _, u := range used {
		if u.Instance == "" || u.doc == nil {
			continue
		}
		d := u.doc
		e := run.Environment{Scenarios: u.Scenarios, Instance: u.Instance, Started: u.Started, Why: u.Why,
			Healthy: len(d.Unhealthy) == 0}
		images := map[string][2]string{}
		if d.Record != nil {
			e.Stack, e.Commit, e.Dirty = d.Record.Stack, d.Record.Commit, d.Record.Dirty
			for _, im := range d.Record.Images {
				images[im.Part] = [2]string{im.Image, im.ID}
			}
		}
		if d.Environment != nil {
			e.Source = d.Environment.Source
			for _, p := range d.Environment.Parts {
				im := images[p.Name]
				e.Parts = append(e.Parts, run.EnvPart{Name: p.Name, Kind: p.Kind, Mode: p.Mode, Reason: p.Reason, Image: im[0], ImageID: im[1]})
			}
		}
		if d.Data != "" || d.Dataset != "" {
			e.Data = &run.EnvData{Action: d.Data, Dataset: d.Dataset}
			if d.Record != nil {
				e.Data.Seed, e.Data.Hash = d.Record.Seed, d.Record.DataHash
			}
		}
		if len(d.Report) > 0 {
			e.Health = mask.JSON(string(d.Report))
		}
		if len(u.end) > 0 && len(d.Report) > 0 {
			e.Changes = healthChanges(d.Report, u.end, u.endAt)
		}
		out = append(out, e)
	}
	return out
}

// partStates reads the state of every dependency, service and surface in
// an envstack health report, which may be wrapped in a result.
func partStates(raw json.RawMessage) (map[string]string, []string) {
	type item struct {
		Name  string `json:"name"`
		State string `json:"state"`
	}
	var r struct {
		Dependencies []item `json:"dependencies"`
		Services     []item `json:"services"`
		Surfaces     []item `json:"surfaces"`
		Report       *struct {
			Dependencies []item `json:"dependencies"`
			Services     []item `json:"services"`
			Surfaces     []item `json:"surfaces"`
		} `json:"report"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return nil, nil
	}
	if r.Report != nil && len(r.Dependencies)+len(r.Services)+len(r.Surfaces) == 0 {
		r.Dependencies, r.Services, r.Surfaces = r.Report.Dependencies, r.Report.Services, r.Report.Surfaces
	}
	if len(r.Dependencies)+len(r.Services)+len(r.Surfaces) == 0 {
		return nil, nil // not a health report, such as an error document
	}
	m := map[string]string{}
	var order []string
	add := func(prefix string, items []item) {
		for _, it := range items {
			k := prefix + it.Name
			if _, ok := m[k]; !ok {
				order = append(order, k)
			}
			m[k] = it.State
		}
	}
	add("", r.Dependencies)
	add("", r.Services)
	add("surface ", r.Surfaces)
	return m, order
}

// healthChanges lists what is in a different state at the end than at
// the start, in the start report's order, then anything new.
func healthChanges(start, end json.RawMessage, at time.Time) []run.HealthChange {
	before, order := partStates(start)
	after, endOrder := partStates(end)
	if before == nil || after == nil {
		return nil
	}
	var out []run.HealthChange
	seen := map[string]bool{}
	for _, k := range append(order, endOrder...) {
		if seen[k] {
			continue
		}
		seen[k] = true
		from, to := before[k], after[k]
		if from == "" {
			from = "absent"
		}
		if to == "" {
			to = "absent"
		}
		if from != to {
			out = append(out, run.HealthChange{Part: k, From: from, To: to, At: at})
		}
	}
	return out
}

// stoppedRest merges the groups that ran and adds the scenarios that
// didn't, each with one errored step that says why.
func stoppedRest(p *plan.Plan, parts []*folderRun, ran [][]string, rest []string, why string) *folderRun {
	out := mergeRuns(p, parts, ran)
	left := map[string]bool{}
	for _, id := range rest {
		left[id] = true
	}
	var all []run.Scenario
	have := map[string]run.Scenario{}
	for _, sc := range out.report.Scenarios {
		have[sc.ID] = sc
	}
	for _, sc := range p.Scenarios {
		if s, ok := have[sc.ID]; ok {
			all = append(all, s)
		} else if left[sc.ID] {
			all = append(all, run.Scenario{ID: sc.ID, Title: sc.Title, Status: run.Errored,
				Steps: []run.Step{{ID: sc.ID + "-env", Name: "get the environment this scenario requires", Status: run.Errored,
					Error: "not run: " + why}}})
		}
	}
	out.report.Scenarios = all
	out.report.Status, out.report.Summary = run.RollUp(all)
	return out
}

// varsFileFor keeps a part folder on the folder's own vars file.
func varsFileFor(dir, given string) string {
	if given != "" {
		return given
	}
	return plan.VarsFile(dir)
}

// ensure runs envstack --json ensure for one environment.
func ensure(bin string, r *plan.Requires, o runOpts) (*ensured, error) {
	req, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	args := []string{"--json", "ensure", "--requires", string(req)}
	if o.stackFile != "" {
		args = append(args, "--file", o.stackFile)
	}
	if o.instance != "" {
		args = append(args, "--instance", o.instance)
	}
	cmd := exec.CommandContext(context.Background(), bin, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, o.log
	err = cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		return nil, err
	}
	var doc ensured
	jerr := json.Unmarshal(out.Bytes(), &doc)
	switch {
	case code == 0 && jerr == nil:
		return &doc, nil
	case code == 1 && jerr == nil && doc.Instance != "":
		if len(doc.Unhealthy) == 0 {
			doc.Unhealthy = []string{"a store or service envstack couldn't name"}
		}
		return &doc, nil
	}
	var e struct {
		Error struct {
			Message string `json:"message"`
			Fix     string `json:"fix"`
		} `json:"error"`
	}
	if json.Unmarshal(out.Bytes(), &e) == nil && e.Error.Message != "" {
		c := code
		if c != 3 {
			c = 2
		}
		return nil, &cliError{Code: c, Message: "envstack ensure: " + e.Error.Message, Fix: e.Error.Fix}
	}
	return nil, &cliError{Code: 2, Message: fmt.Sprintf("envstack ensure exited %d without an answer Proofstack can read", code),
		Fix: "run envstack ensure --requires '" + string(req) + "' by hand to see what it says"}
}

// partFolder copies a test folder with only some scenarios' files, so a
// group runs alone. The other files (the runtime, vars, bodies) come too.
func partFolder(dir string, p *plan.Plan, keep []string) (string, error) {
	kept := map[string]bool{}
	for _, id := range keep {
		kept[id] = true
	}
	skip := map[string]bool{}
	part := plan.Plan{Schema: plan.Schema, Title: p.Title}
	for _, sc := range p.Scenarios {
		if kept[sc.ID] {
			part.Scenarios = append(part.Scenarios, sc)
		}
		if !kept[sc.ID] && sc.Source != nil && sc.Source.File != "" {
			skip[filepath.Clean(sc.Source.File)] = true
		}
	}
	tmp, err := os.MkdirTemp("", "proofstack-part-")
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".proofstack" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(tmp, rel), 0o755)
		}
		if skip[rel] || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tmp, rel), b, info.Mode().Perm())
	})
	if err == nil && curl.IsSourceOnly(dir) {
		// One file holds every scenario, so write it with only the kept ones.
		files, _ := curl.Emit(&part)
		if files, err = curl.SourceOnly(&part, files); err == nil {
			err = backend.Write(tmp, files[:1])
		}
	}
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	return tmp, nil
}

// mergeRuns makes one report of runs of parts of a plan, with the
// scenarios back in plan order.
// A part's scenarios come back in the group's order, so they are matched
// by position: a hurl file with no scenario line gets its ID from where
// it sits, which changes in a part folder.
func mergeRuns(p *plan.Plan, parts []*folderRun, groups [][]string) *folderRun {
	first := parts[0]
	r := *first.report
	byID := map[string]run.Scenario{}
	var dur int64
	out := &folderRun{plan: p}
	for i, part := range parts {
		for j, sc := range part.report.Scenarios {
			if i < len(groups) && len(part.report.Scenarios) == len(groups[i]) {
				sc.ID = groups[i][j]
			}
			byID[sc.ID] = sc
		}
		dur += part.report.DurationMs
		out.secrets = append(out.secrets, part.secrets...)
		if out.err == nil {
			out.err = part.err
		}
	}
	r.Scenarios = nil
	for _, sc := range p.Scenarios {
		if s, ok := byID[sc.ID]; ok {
			r.Scenarios = append(r.Scenarios, s)
		}
	}
	r.DurationMs = dur
	r.Plan.Hash = plan.Hash(p)
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	out.report = &r
	return out
}

// envStopped answers a run that stopped before its first step because
// the environment wasn't healthy: the health report, and exit 1.
func (a *app) envStopped(bad *envUnhealthy, envs []envUsed) error {
	doc := map[string]any{"status": "not_run", "error": &cliError{Code: 1, Message: bad.message,
		Fix: "run envstack health --instance " + bad.doc.Instance + " to see how to fix it, then run the tests again"},
		"scenarios": bad.scenarios, "instance": bad.doc.Instance, "unhealthy": bad.doc.Unhealthy}
	if len(bad.doc.Report) > 0 {
		doc["report"] = bad.doc.Report
	}
	if len(envs) > 0 {
		doc["environment"] = envs
	}
	_ = a.result(doc, func(w io.Writer) {
		fmt.Fprintf(w, "No step ran: %s.\n", bad.message)
		fmt.Fprintf(w, "Run envstack health --instance %s to see how to fix it, then run the tests again.\n", bad.doc.Instance)
	})
	return &cliError{Code: 1, Message: bad.message, shown: true}
}

package sqlrun

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// SegmentDir is where a run writes the pieces of a plan that it runs
// between sql steps, inside the test folder.
const SegmentDir = ".proofstack/segments"

// Has reports whether a plan has any step Proofstack runs itself: a sql,
// seed, data, live or speed step.
func Has(p *plan.Plan) bool {
	for _, sc := range p.Scenarios {
		if scenarioHasSQL(sc) {
			return true
		}
	}
	return false
}

// own says whether Proofstack runs a step itself, between the back end's.
func own(st plan.Step) bool { return plan.Own(st.Kind) }

// Connections lists the var names a plan's sql steps connect with.
func Connections(p *plan.Plan) []string {
	seen := map[string]bool{}
	var out []string
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			if st.SQL != nil && !seen[st.SQL.Connection] {
				seen[st.SQL.Connection] = true
				out = append(out, st.SQL.Connection)
			}
		}
	}
	return out
}

// Segment runs a folder that holds no sql steps, with vars set, and
// returns its report, the raw values its steps captured and what the back
// end wrote to stderr. Captured values are only handed to the steps that
// follow; they never go in a report unmasked, and Interleave masks the
// stderr before handing it back.
type Segment func(ctx context.Context, dir string, vars map[string]string) (*run.Report, map[string]string, string, error)

// Folder is a test folder whose plan has sql steps, and the back end that
// runs the rest of it.
type Folder struct {
	Dir    string
	Plan   *plan.Plan
	Format string
	Emit   func(*plan.Plan) ([]backend.File, []backend.Gap)
	Run    Segment
	Vars   []plan.RunVar
	Commit string
	Query  Querier    // nil means Postgres
	Read   DataReader // nil means Read: the real stores
	// Envstack is the envstack binary seed steps run; empty means look
	// it up on PATH.
	Envstack string
}

// Interleave runs a plan with sql steps for a back end that can't run them
// itself. Each scenario is cut at its sql steps: the steps between are
// written by the back end into a segment folder and run with the vars and
// every value captured so far, and Proofstack runs each sql step itself.
// Scenarios without sql steps run together in one segment. A scenario
// stops at its first step that does not pass, as it does in every back end.
//
// It returns the report, 1 when a step failed or errored (0 otherwise) and
// the back end's stderr from every segment, masked.
func Interleave(ctx context.Context, f Folder) (*run.Report, int, string, error) {
	// A plan that breaks a rule sql steps rely on (a connection string in
	// place of a var name, a retried write, a wait across a sql step)
	// would run wrongly, so refuse it here as well as in validate.
	if errs := plan.Check(f.Plan); len(errs) > 0 {
		return nil, 0, "", fmt.Errorf("the plan can't run: %s", errs[0])
	}
	if HasSeed(f.Plan) && f.Envstack == "" {
		bin, err := exec.LookPath("envstack")
		if err != nil {
			return nil, 0, "", ErrNoEnvstack
		}
		f.Envstack = bin
	}
	segRoot := filepath.Join(f.Dir, SegmentDir)
	if err := os.RemoveAll(segRoot); err != nil {
		return nil, 0, "", err
	}
	vars := map[string]string{}
	var secrets []string
	for _, v := range f.Vars {
		vars[v.Name] = v.Value
		if v.Secret {
			secrets = append(secrets, v.Value)
		}
	}
	mask := run.NewMasker(secrets)
	// The steps around a sql step never need the connection string, so a
	// segment's plan does not declare the connection vars at all: its run
	// then can't load them from the environment or pass them on a command
	// line.
	conns := map[string]bool{}
	for _, c := range Connections(f.Plan) {
		conns[c] = true
	}
	subVars := make([]plan.Var, 0, len(f.Plan.Vars))
	for _, v := range f.Plan.Vars {
		if !conns[v.Name] {
			subVars = append(subVars, v)
		}
	}
	// A data step's address can be one the steps around it use too, such
	// as WireMock's, so it stays declared, but any password in it is
	// masked from the start.
	for _, sc := range f.Plan.Scenarios {
		for _, st := range sc.Steps {
			if st.Data != nil {
				if v := vars[st.Data.Connection]; v != "" {
					mask.Add(Secrets(v)...)
				}
			}
		}
	}
	for c := range conns {
		if v := vars[c]; v != "" {
			mask.Add(Secrets(v)...)
		}
	}

	started := time.Now().UTC()
	r := &run.Report{
		Schema:    run.Schema,
		Plan:      run.PlanRef{Title: f.Plan.Title, Ticket: f.Plan.Ticket, Hash: plan.Hash(f.Plan)},
		Format:    f.Format,
		Commit:    f.Commit,
		StartedAt: started.Truncate(time.Millisecond),
	}
	if v, ok := vars["base_url"]; ok && !run.SecretName("base_url") {
		r.Target = v
	}
	results := make([]*run.Scenario, len(f.Plan.Scenarios))
	segN := 0
	exitErr := 0
	var stderr []string
	runSeg := func(scs []plan.Scenario, extra map[string]string) (*run.Report, map[string]string, string, error) {
		segN++
		name := fmt.Sprintf("%03d", segN)
		dir := filepath.Join(segRoot, name)
		sub := &plan.Plan{Schema: plan.Schema, Title: f.Plan.Title, Ticket: f.Plan.Ticket, Target: f.Plan.Target, Vars: subVars, Scenarios: scs}
		files, gaps := f.Emit(sub)
		if len(gaps) > 0 {
			return nil, nil, "", fmt.Errorf("the %s back end could not write the steps around a sql step: %s", f.Format, gaps[0])
		}
		if err := backend.Write(dir, files); err != nil {
			return nil, nil, "", err
		}
		// The steps around a sql step never need the connection string.
		all := map[string]string{}
		for k, v := range vars {
			if !conns[k] {
				all[k] = v
			}
		}
		for k, v := range extra {
			all[k] = v
		}
		rep, caps, errText, err := f.Run(ctx, dir, all)
		if t := strings.TrimSpace(errText); t != "" {
			stderr = append(stderr, t)
		}
		return rep, caps, filepath.ToSlash(filepath.Join(SegmentDir, name)), err
	}

	// Scenarios run in plan order, since a later one may rely on what an
	// earlier one wrote. Neighbouring scenarios with no sql step run
	// together, in one segment.
	var plain []plan.Scenario
	var plainIdx []int
	flush := func() error {
		if len(plain) == 0 {
			return nil
		}
		rep, _, rel, err := runSeg(plain, nil)
		if err != nil {
			return err
		}
		byID := map[string]run.Scenario{}
		if rep != nil {
			for _, s := range rep.Scenarios {
				byID[s.ID] = s
			}
		}
		for k, i := range plainIdx {
			s, ok := byID[plain[k].ID]
			if !ok {
				s = skipped(plain[k], "the back end did not report this scenario")
			}
			rebase(&s, rel)
			results[i] = &s
		}
		plain, plainIdx = nil, nil
		return nil
	}

	for i, sc := range f.Plan.Scenarios {
		if !scenarioHasSQL(sc) {
			plain, plainIdx = append(plain, sc), append(plainIdx, i)
			continue
		}
		if err := flush(); err != nil {
			return nil, 0, "", err
		}
		out := run.Scenario{ID: sc.ID, Title: sc.Title, Steps: []run.Step{}}
		captured := map[string]string{}
		stopped := false
		steps := sc.Steps
		clients := NewLive()
		for len(steps) > 0 {
			if stopped {
				for _, st := range steps {
					out.Steps = append(out.Steps, run.Step{ID: st.ID, Name: st.Name, Status: run.Skipped})
				}
				break
			}
			if own(steps[0]) {
				st := steps[0]
				steps = steps[1:]
				all := map[string]string{}
				for k, v := range vars {
					all[k] = v
				}
				for k, v := range captured {
					all[k] = v
				}
				var res run.Step
				var caps map[string]string
				switch st.Kind {
				case plan.KindSeed:
					res, caps = Seed(ctx, f.Envstack, st, all, mask)
				case plan.KindData:
					res, caps = DataStep(ctx, st, all, mask, f.Read)
				case plan.KindLive:
					res, caps = clients.Step(ctx, st, all, mask)
				case plan.KindSpeed:
					res = clients.Speed(ctx, st, all, mask)
				default:
					res, caps = Step(ctx, st, all, mask, f.Query)
				}
				out.Steps = append(out.Steps, res)
				out.DurationMs += res.DurationMs
				for k, v := range caps {
					captured[k] = v
				}
				stopped = res.Status != run.Passed
				continue
			}
			// The steps up to the next sql step, as one segment.
			n := 0
			for n < len(steps) && !own(steps[n]) {
				n++
			}
			part := sc
			part.Steps = steps[:n]
			steps = steps[n:]
			rep, caps, rel, err := runSeg([]plan.Scenario{part}, captured)
			if err != nil {
				clients.Close()
				return nil, 0, "", err
			}
			if rep == nil || len(rep.Scenarios) == 0 {
				for _, st := range part.Steps {
					out.Steps = append(out.Steps, run.Step{ID: st.ID, Name: st.Name, Status: run.Errored, Error: "the back end reported no result"})
				}
				stopped = true
				exitErr = 1
				continue
			}
			s := rep.Scenarios[0]
			rebase(&s, rel)
			// A capture the back end masked can't be handed on, so later
			// steps get the raw value only when the back end gave it.
			for _, step := range s.Steps {
				for _, c := range step.Captures {
					if _, ok := caps[c.Name]; !ok && !c.Masked {
						captured[c.Name] = c.Value
					}
				}
				if step.Status != run.Passed {
					stopped = true
				}
			}
			for k, v := range caps {
				captured[k] = v
				if run.SecretName(k) {
					mask.Add(v)
				}
			}
			out.Steps = append(out.Steps, s.Steps...)
			out.DurationMs += s.DurationMs
		}
		if left := clients.Leftover(mask); left != "" && !stopped {
			for k := len(out.Steps) - 1; k >= 0; k-- {
				if out.Steps[k].Live != nil {
					out.Steps[k].Status, out.Steps[k].Error = run.Failed, left
					break
				}
			}
		}
		clients.Close()
		out.Status = run.ScenarioStatus(out.Steps)
		results[i] = &out
	}
	if err := flush(); err != nil {
		return nil, 0, "", err
	}
	for _, s := range results {
		r.Scenarios = append(r.Scenarios, *s)
	}
	r.DurationMs = time.Since(started).Milliseconds()
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	if err := mask.Report(r); err != nil {
		return nil, 0, "", err
	}
	return r, exitErr, mask.Text(strings.Join(stderr, "\n")), nil
}

func scenarioHasSQL(sc plan.Scenario) bool {
	for _, st := range sc.Steps {
		if own(st) {
			return true
		}
	}
	return false
}

func skipped(sc plan.Scenario, why string) run.Scenario {
	out := run.Scenario{ID: sc.ID, Title: sc.Title, Status: run.Errored}
	for _, st := range sc.Steps {
		out.Steps = append(out.Steps, run.Step{ID: st.ID, Name: st.Name, Status: run.Errored, Error: why})
	}
	return out
}

// rebase makes a segment's attachment paths relative to the test folder.
func rebase(s *run.Scenario, rel string) {
	for i := range s.Steps {
		for k, a := range s.Steps[i].Attachments {
			if !filepath.IsAbs(a.Path) {
				s.Steps[i].Attachments[k].Path = filepath.ToSlash(filepath.Join(rel, a.Path))
			}
		}
	}
}

// WithSQL adds what Interleave gives a back end to its caps: the sql step
// kind and its expect and capture subjects. Checks on a sql step are run
// by Proofstack, so they take every op the back end claims.
func WithSQL(c plan.Caps) plan.Caps {
	c.Kinds = append(append([]string{}, c.Kinds...), plan.KindSQL, plan.KindSeed, plan.KindData, plan.KindLive, plan.KindSpeed)
	c.Subjects = append(append([]string{}, c.Subjects...), append(append([]string{"rows"}, Subjects...), plan.SpeedSubjects...)...)
	c.Captures = append(append([]string{}, c.Captures...), Subjects...)
	for _, op := range plan.RowsOps {
		if !has(c.Ops, op) {
			c.Ops = append(c.Ops, op)
		}
	}
	c.Features = append(append([]string{}, c.Features...), "eventually")
	return c
}

func has(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

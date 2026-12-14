// Package conformance holds every back end to the same bar: a kitchen-sink
// plan that uses every step kind and expect operator, a mock API that
// serves it in a pass mode and a fail-on-purpose mode, and the results both
// runs must give. A back end passes when what it emits reads back to the
// same plan, both runs match, and every claim in its caps was confirmed.
package conformance

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

//go:embed kitchen-sink.json
var kitchenSink []byte

//go:embed expected.json
var expectedJSON []byte

// Modes the mock serves, in the order the suite runs them.
var Modes = []string{"pass", "fail"}

// DBEnv names the environment variable that holds a Postgres connection
// string for the database checks scenario. Without it that scenario is
// skipped, and the claims only it can confirm are listed as untested
// rather than failed.
const DBEnv = "PROOFSTACK_CONFORMANCE_DB"

// needsDB is what a scenario that uses it needs a database for.
const needsDB = "a database: set " + DBEnv + " to a Postgres connection string"

// needsEnvstack is what a scenario with seed steps needs: the suite starts
// no stack, so those scenarios always skip and their claims stay untested.
const needsEnvstack = "a stack: seed steps make data through Envstack, which the suite doesn't start"

// KitchenSink is the plan every back end runs.
func KitchenSink() (*plan.Plan, error) {
	var p plan.Plan
	if err := json.Unmarshal(kitchenSink, &p); err != nil {
		return nil, fmt.Errorf("kitchen-sink.json: %w", err)
	}
	return &p, nil
}

// Expected is what one step must give in a run. Only the fields that are
// set are compared; a step with no entry must pass.
type Expected struct {
	Status   string            `json:"status"`
	Tries    int               `json:"tries,omitempty"`
	Captures map[string]string `json:"captures,omitempty"`
	Expects  []ExpectedCheck   `json:"expects,omitempty"`
}

// ExpectedCheck is one check's status, and on a failure the value that
// actually came back.
type ExpectedCheck struct {
	Status string          `json:"status"`
	Actual json.RawMessage `json:"actual,omitempty"`
}

// LoadExpected reads expected.json: mode, then step id.
func LoadExpected() (map[string]map[string]Expected, error) {
	var e map[string]map[string]Expected
	if err := json.Unmarshal(expectedJSON, &e); err != nil {
		return nil, fmt.Errorf("expected.json: %w", err)
	}
	return e, nil
}

// Report is how a back end did.
type Report struct {
	Format      string           `json:"format"`
	Passed      bool             `json:"passed"`
	Scenarios   []ScenarioResult `json:"scenarios"`
	Confirmed   []string         `json:"confirmed"`
	Unconfirmed []string         `json:"unconfirmed,omitempty"`
	// Untested lists claims only the database checks scenario confirms,
	// when no database was given to run it.
	Untested []string `json:"untested,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

// ScenarioResult is one kitchen-sink scenario: skipped because the caps
// don't claim what it needs, or held to its round trip and both runs.
type ScenarioResult struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"` // passed, failed, skipped
	Missing  []string `json:"missing,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

// Run holds one back end to the suite. work is a folder it can write in.
func Run(ctx context.Context, b backend.Backend, work string) (*Report, error) {
	p, err := KitchenSink()
	if err != nil {
		return nil, err
	}
	want, err := LoadExpected()
	if err != nil {
		return nil, err
	}
	claims := b.Caps().Claims()
	has := map[string]bool{"native " + b.Name(): true}
	for _, c := range claims {
		has[c] = true
	}

	rep := &Report{Format: b.Name(), Confirmed: []string{}}
	results := map[string]*ScenarioResult{}
	var order []*ScenarioResult
	sub := *p
	sub.Scenarios = nil
	db := os.Getenv(DBEnv)
	for _, sc := range p.Scenarios {
		r := &ScenarioResult{ID: sc.ID, Title: sc.Title}
		for _, u := range plan.Uses(sc) {
			if !has[u] {
				r.Missing = append(r.Missing, u)
			}
		}
		if db == "" && len(r.Missing) == 0 && slices.Contains(plan.Uses(sc), "kind "+plan.KindSQL) {
			r.Missing = append(r.Missing, needsDB)
		}
		if len(r.Missing) == 0 && slices.Contains(plan.Uses(sc), "kind "+plan.KindSeed) {
			r.Missing = append(r.Missing, needsEnvstack)
		}
		if len(r.Missing) > 0 {
			r.Status = run.Skipped
		} else {
			sub.Scenarios = append(sub.Scenarios, sc)
		}
		order = append(order, r)
		results[sc.ID] = r
	}
	var general []string // problems not tied to a kitchen-sink scenario
	problem := func(id, format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		if r := results[id]; r != nil {
			r.Problems = append(r.Problems, msg)
		} else {
			general = append(general, fmt.Sprintf("%q: %s", id, msg))
		}
	}

	// Emit, then read back: the round trip must give the same plan.
	files, gaps := b.Emit(&sub)
	for _, g := range gaps {
		problem(g.Scenario, "emit: %s", g)
	}
	// Scenarios the back end couldn't write already failed; the rest go on.
	emitted := sub
	emitted.Scenarios = nil
	for _, sc := range sub.Scenarios {
		if len(results[sc.ID].Problems) == 0 {
			emitted.Scenarios = append(emitted.Scenarios, sc)
		}
	}
	dir := filepath.Join(work, b.Name())
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("%s already holds files; give an empty folder", dir)
	}
	if err := backend.Write(dir, files); err != nil {
		return nil, err
	}
	got, err := b.Read(dir)
	if err != nil {
		for _, sc := range emitted.Scenarios {
			problem(sc.ID, "read: %v", err)
		}
	} else {
		roundTrip(&emitted, got, problem)
	}

	// Run in both modes and compare with the expected results.
	srv := httptest.NewServer(Mock())
	defer srv.Close()
	for _, mode := range Modes {
		vars := map[string]string{"base_url": srv.URL + "/" + mode}
		if db != "" {
			vars["db"] = db
		}
		r, err := b.Run(ctx, dir, vars)
		if errors.Is(err, backend.ErrToolMissing) {
			return nil, err
		}
		if err != nil {
			for _, sc := range emitted.Scenarios {
				problem(sc.ID, "%s run: %v", mode, err)
			}
			continue
		}
		compareRun(mode, &emitted, r, want[mode], problem)
	}

	// Each scenario that held up confirms every claim it uses.
	confirmed := map[string]bool{}
	for _, sc := range sub.Scenarios {
		r := results[sc.ID]
		if len(r.Problems) > 0 {
			r.Status = run.Failed
			continue
		}
		r.Status = run.Passed
		for _, u := range plan.Uses(sc) {
			confirmed[u] = true
		}
	}
	// Claims that only scenarios skipped for want of a database or a stack
	// use are untested, not failed.
	onlyDB := map[string]bool{}
	other := map[string]bool{}
	for _, sc := range p.Scenarios {
		m := results[sc.ID].Missing
		envScenario := slices.Contains(m, needsDB) || slices.Contains(m, needsEnvstack)
		for _, u := range plan.Uses(sc) {
			if envScenario {
				onlyDB[u] = true
			} else {
				other[u] = true
			}
		}
	}
	for u := range other {
		delete(onlyDB, u)
	}
	for _, c := range claims {
		switch {
		case confirmed[c]:
			rep.Confirmed = append(rep.Confirmed, c)
		case onlyDB[c]:
			rep.Untested = append(rep.Untested, c)
		default:
			rep.Unconfirmed = append(rep.Unconfirmed, c)
		}
	}
	rep.Problems = append(rep.Problems, general...)
	for _, r := range order {
		rep.Scenarios = append(rep.Scenarios, *r)
		for _, pr := range r.Problems {
			rep.Problems = append(rep.Problems, r.ID+": "+pr)
		}
	}
	for _, c := range rep.Unconfirmed {
		rep.Problems = append(rep.Problems, fmt.Sprintf("caps claim %q, but no scenario that uses it held up", c))
	}
	rep.Passed = len(rep.Problems) == 0
	return rep, nil
}

// roundTrip compares each scenario read back with the one emitted.
func roundTrip(want, got *plan.Plan, problem func(string, string, ...any)) {
	read := map[string]plan.Scenario{}
	for _, sc := range got.Scenarios {
		sc.Source = nil
		for j := range sc.Steps {
			sc.Steps[j].Source = nil
		}
		read[sc.ID] = sc
	}
	for _, sc := range want.Scenarios {
		back, ok := read[sc.ID]
		if !ok {
			problem(sc.ID, "round trip: the scenario was not read back")
			continue
		}
		if line := firstDiff(back, sc); line != "" {
			problem(sc.ID, "round trip changed the plan: %s", line)
		}
	}
	if got.Title != want.Title || !slices.Equal(got.Vars, want.Vars) {
		for _, sc := range want.Scenarios {
			problem(sc.ID, "round trip changed the plan's title or vars")
		}
	}
}

// firstDiff is the first line where got and want differ as indented JSON.
func firstDiff(got, want any) string {
	a, _ := json.MarshalIndent(got, "", " ")
	b, _ := json.MarshalIndent(want, "", " ")
	if bytes.Equal(a, b) {
		return ""
	}
	al, bl := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	for i := range max(len(al), len(bl)) {
		var x, y string
		if i < len(al) {
			x = strings.TrimSpace(al[i])
		}
		if i < len(bl) {
			y = strings.TrimSpace(bl[i])
		}
		if x != y {
			return fmt.Sprintf("line %d is %s, want %s", i+1, x, y)
		}
	}
	return "the JSON differs"
}

// compareRun holds each step of a run to its expected result.
func compareRun(mode string, p *plan.Plan, r *run.Report, want map[string]Expected, problem func(string, string, ...any)) {
	steps := map[string]run.Step{}
	for _, sc := range r.Scenarios {
		for _, st := range sc.Steps {
			steps[st.ID] = st
		}
	}
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			got, ok := steps[st.ID]
			if !ok {
				problem(sc.ID, "%s run: %s is missing from the Run IR", mode, st.ID)
				continue
			}
			w, ok := want[st.ID]
			if !ok {
				w = Expected{Status: run.Passed}
			}
			for _, msg := range compareStep(got, w) {
				problem(sc.ID, "%s run: %s %s", mode, st.ID, msg)
			}
		}
	}
}

func compareStep(got run.Step, w Expected) []string {
	var out []string
	if got.Status != w.Status {
		msg := fmt.Sprintf("is %s, want %s", got.Status, w.Status)
		if got.Error != "" {
			msg += " (" + got.Error + ")"
		}
		out = append(out, msg)
	}
	if w.Tries > 0 && got.Tries != w.Tries {
		out = append(out, fmt.Sprintf("took %d tries, want %d", got.Tries, w.Tries))
	}
	captured := map[string]string{}
	for _, c := range got.Captures {
		captured[c.Name] = c.Value
	}
	for name, v := range w.Captures {
		if captured[name] != v {
			out = append(out, fmt.Sprintf("captured %s as %q, want %q", name, captured[name], v))
		}
	}
	if w.Expects == nil {
		return out
	}
	if len(got.Expects) != len(w.Expects) {
		return append(out, fmt.Sprintf("has %d check results, want %d", len(got.Expects), len(w.Expects)))
	}
	for i, e := range w.Expects {
		g := got.Expects[i]
		if g.Status != e.Status {
			out = append(out, fmt.Sprintf("check %d (%s %s) is %s, want %s", i+1, g.Subject, g.Op, g.Status, e.Status))
		}
		if len(e.Actual) > 0 && !sameJSON(g.Actual, e.Actual) {
			out = append(out, fmt.Sprintf("check %d (%s %s) got actual %s, want %s", i+1, g.Subject, g.Op, orNone(g.Actual), e.Actual))
		}
	}
	return out
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return bytes.Equal(ja, jb)
}

func orNone(v json.RawMessage) string {
	if len(v) == 0 {
		return "none"
	}
	return string(v)
}

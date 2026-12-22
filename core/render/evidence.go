package render

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/live"
	"github.com/JustinTurkaly/proofstack/core/mutate"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
	"github.com/JustinTurkaly/proofstack/core/usage"
)

//go:embed templates/evidence.html
var evidencePage string

var evidenceTmpl = template.Must(template.New("evidence").Funcs(template.FuncMap{
	"sym": func(status string) string {
		switch status {
		case run.Passed:
			return "✓"
		case run.Failed, run.Errored:
			return "✕"
		}
		return "–"
	},
	"isNull": func(v string) bool { return v == run.Null },
	"inc":    func(i int) int { return i + 1 },
}).Parse(evidencePage))

// EvidencePage renders a run as one self-contained HTML page: no fonts or
// files from elsewhere, and no scripts unless a step has an execution replay,
// whose viewer is the page's one script (it reads its data as JSON and puts
// every value in as text). p is optional; with it, steps also show the
// request they sent or, for a browser step, what it did in words. gaps, if
// any, are listed at the top: requirements the plan doesn't cover. dir is the
// test folder the run's attachment paths are relative to; screenshots in it
// are put into the page. With dir empty, attachments are only named.
func EvidencePage(r *run.Report, p *plan.Plan, gaps []string, dir string) ([]byte, error) {
	v := evidenceModel(r, p, dir)
	v.Gaps = gaps
	var buf bytes.Buffer
	if err := evidenceTmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ScenarioAnchor is the id the evidence page gives a scenario's section, so
// a link or a recording can go straight to it.
func ScenarioAnchor(id string) string { return "scenario-" + id }

type evView struct {
	Title, Ticket, Format, Commit, When, Duration string
	Started                                       string // RFC 3339, for the page's meta tag
	Status                                        string
	Verdict                                       string
	Passed, Failed, Skipped, Errored, Total       int
	Gaps                                          []string // coverage gaps against the spec
	Failures                                      []evFailure
	Recordings                                    []evRecording // walkthroughs of the whole run
	Envs                                          []evEnv       // what the scenarios ran against, from Envstack
	Cost                                          *evCost       // what the PR cost to build (HONEY-238)
	Mutation                                      *evMutation   // how strongly the tests prove each requirement (HONEY-240)
	Scenarios                                     []evScenario
	Replays                                       *pageReplays // data for the Replay viewer, nil without replays
}

// evRecording is a recorded walkthrough: shown in the page when it is a
// GIF small enough to put in, otherwise named by its path.
type evRecording struct {
	Src        template.URL // a data: URI
	Video      bool         // Src is an MP4
	Path, Note string
}

type evFailure struct {
	ID, Name, Scenario, Why string
}

type evScenario struct {
	Anchor                  string
	Title, Status, Duration string
	Passed, Total           int
	Clip                    *evRecording // the browser going through it, when recorded
	Steps                   []evStep
}

type evStep struct {
	ID, Name, Status, Duration string
	Method, URL                string
	Action                     string // for a browser step: what it did, in words
	Command                    string // for a cli step: the command line
	Query                      *evQuery
	Live                       *evLive
	Speed                      *evSpeed
	UI                         bool
	App                        bool // a UI step a native app's own test took
	Tries                      int
	Waited                     string
	StoppedBy, StoppedByName   string // for a skipped step: the step that stopped it
	Checks                     []evCheck
	Captures                   []run.Captured
	Response                   *run.Response // body pretty-printed
	BodyJSON, StdoutJSON       template.HTML // the body or stdout as highlighted JSON, when it is JSON
	Shots                      []evShot      // screenshots, put into the page
	Files                      []string      // other attachments, by name and path
	Error                      string
	Open                       bool
	Replay                     *evReplay // the Go code the step's request ran (run --replay)
	// GroupStart opens a setup block's group before this step, and
	// GroupEnd closes it after; the steps between are the block's.
	GroupStart *evGroup
	GroupEnd   bool
}

// evGroup is one setup block's steps in a scenario, shown together under
// the block's title, closed unless one of them failed.
type evGroup struct {
	Title, Status string
	Passed, Total int
	Open          bool
}

// evQuery is a sql step's query and the rows it gave, for the page.
type evQuery struct {
	Connection, Text, Line string // Line: the query on one short line, for the summary
	// Store names what a data step read (Redis, Aerospike, Pulsar,
	// WireMock); a sql query leaves it empty.
	Store     string
	Params    []string
	Write     bool
	Columns   []string
	Rows      []evRow
	RowCount  int
	Truncated bool
}

// evLive is what a live step did and its clients' messages, one lane each.
type evLive struct {
	Call      bool     // some of the clients are in a call
	Line      string   // what the step does, on one line
	Does      []string // and in full, one line an action
	Lanes     []string // the clients
	Rows      []evMessage
	Earlier   int
	Truncated bool
}

// evSpeed is what a speed step measured: each limit with every round's
// number, and the rest of the numbers under them.
type evSpeed struct {
	Line       string
	Limits     []evLimit
	Heads      []string // Round 1, Round 2, ...
	Rows       []evSpeedRow
	Noisy      bool
	FirstError string
}

// evLimit is one limit: what it is on, the number judged, and how much of
// the limit it used, for the bar.
type evLimit struct {
	Name, Limit, Got string
	OK               bool
	Fill             int // percent, up to 100
	Bar              bool
	Rounds           []evRoundCell
}

type evRoundCell struct {
	Text string
	OK   bool
}

type evSpeedRow struct {
	Name  string
	Cells []string
}

// evMessage is one message or connection change, in its client's lane.
type evMessage struct {
	N          int // from 0, for the walkthrough's one-by-one reveal
	Lane       int // from 1
	At         string
	Client     string
	Conn       int // set only after a reconnect
	Dir, Arrow string
	Event      string // what happened, or the message's event
	Topic      string
	Body       string
	Bad        bool // the server refused or lost it
	Cut        bool
}

type evRow struct {
	N     int // from 0, for the replay's one-by-one reveal
	Cells []string
}

type evShot struct {
	Name string
	Src  template.URL // a data: URI
}

type evCheck struct {
	What, Expected, Got, Status, Message string
	Not                                  bool   // expected the opposite of Expected
	Detail                               string // a failed native check, as the back end reported it
}

// evEnv is a short summary of one environment a run used, with Envstack's
// full health report one click away.
type evEnv struct {
	Title    string   // the stack and instance
	Facts    []evFact // short facts: source, commit, data
	Parts    []evFact // each part and its mode
	Changes  []string // health that changed during the run
	Healthy  bool
	Health   template.HTML // the full report as highlighted JSON
	HealthOK bool
}

type evFact struct{ Name, Value, Note string }

func envViews(envs []run.Environment) []evEnv {
	var out []evEnv
	for _, e := range envs {
		v := evEnv{Title: e.Instance, Healthy: e.Healthy}
		if e.Stack != "" {
			v.Title = e.Stack + " · " + e.Instance
		}
		if len(e.Scenarios) > 0 {
			v.Facts = append(v.Facts, evFact{Name: "Scenarios", Value: strings.Join(e.Scenarios, ", ")})
		}
		if e.Source != "" {
			v.Facts = append(v.Facts, evFact{Name: "Chosen by", Value: e.Source})
		}
		start := "already running"
		if e.Started {
			start = "started for this run"
		}
		v.Facts = append(v.Facts, evFact{Name: "Stack", Value: start, Note: e.Why})
		if e.Commit != "" {
			c := short(e.Commit)
			if e.Dirty {
				c += " with uncommitted changes"
			}
			v.Facts = append(v.Facts, evFact{Name: "Services at", Value: c})
		}
		if d := e.Data; d != nil {
			val := d.Action
			if d.Dataset != "" {
				val = strings.TrimSpace(val + " " + d.Dataset)
			}
			if d.Seed != nil {
				val += fmt.Sprintf(", seed %d", *d.Seed)
			}
			v.Facts = append(v.Facts, evFact{Name: "Data", Value: val, Note: shortHash(d.Hash)})
		}
		for _, p := range e.Parts {
			note := p.Image
			if p.ImageID != "" {
				note = strings.TrimSpace(note + " " + shortHash(p.ImageID))
			}
			v.Parts = append(v.Parts, evFact{Name: p.Name, Value: p.Mode, Note: note})
		}
		for _, c := range e.Changes {
			v.Changes = append(v.Changes, fmt.Sprintf("%s went from %s to %s (seen %s)", c.Part, c.From, c.To, c.At.UTC().Format("15:04:05 UTC")))
		}
		if len(e.Health) > 0 {
			v.Health, v.HealthOK = jsonView(string(e.Health))
		}
		out = append(out, v)
	}
	return out
}

// evCost is what the PR this run checks cost to build: model usage from
// the agent's session logs and the PR's CI minutes, with what wasn't
// measured named, never estimated.
type evCost struct {
	Title   string
	Facts   []evFact
	Models  []evFact
	Unknown []string
}

func costView(u *usage.Record) *evCost {
	if u == nil {
		return nil
	}
	c := &evCost{Title: u.Branch}
	if u.PR > 0 {
		c.Title = fmt.Sprintf("PR #%d", u.PR)
	}
	if u.Ticket != "" {
		c.Facts = append(c.Facts, evFact{Name: "Ticket", Value: u.Ticket})
	}
	if len(u.Sessions) > 0 {
		calls := 0
		for _, s := range u.Sessions {
			calls += s.Calls
		}
		c.Facts = append(c.Facts, evFact{Name: "Agent sessions", Value: fmt.Sprintf("%d, %s of session time", len(u.Sessions), usage.Duration(u.Seconds)), Note: fmt.Sprintf("%d model calls", calls)})
	}
	if u.Tokens != nil {
		val := usage.Count(u.Tokens.Total())
		if u.Partial() {
			val += " (measured calls only)"
		}
		c.Facts = append(c.Facts, evFact{Name: "Tokens", Value: val, Note: fmt.Sprintf("%s in, %s out, %s cache read, %s cache write", usage.Count(u.Tokens.Input), usage.Count(u.Tokens.Output), usage.Count(u.Tokens.CacheRead), usage.Count(u.Tokens.CacheWrite))})
	} else {
		c.Facts = append(c.Facts, evFact{Name: "Tokens", Value: "unknown"})
	}
	if u.CI != nil {
		c.Facts = append(c.Facts, evFact{Name: "CI", Value: fmt.Sprintf("%d billable minutes over %d runs", u.CI.Minutes, u.CI.Runs), Note: fmt.Sprintf("about $%.2f at $%g a minute", u.CI.Cost, u.CI.Rate)})
	} else {
		c.Facts = append(c.Facts, evFact{Name: "CI", Value: "unknown"})
	}
	for _, m := range u.Models {
		c.Models = append(c.Models, evFact{Name: m.Model, Value: fmt.Sprintf("%d calls, %s tokens", m.Calls, usage.Count(m.Tokens.Total()))})
	}
	c.Unknown = u.Unknown
	return c
}

// evMutation is a mutation run: for each requirement, how many deliberate
// changes to its code a linked test caught, and the changes none did.
type evMutation struct {
	Summary string
	Weak    bool
	Reqs    []evFact
	Missed  []string
	Unknown []string
}

func mutationView(m *mutate.Result) *evMutation {
	if m == nil {
		return nil
	}
	v := &evMutation{Unknown: m.Unknown}
	weak := m.Weak()
	switch len(weak) {
	case 0:
		v.Summary = fmt.Sprintf("A linked test caught at least one of the %d changes made to each requirement's code.", len(m.Mutants))
	case 1:
		v.Summary = weak[0] + " is only weakly proven: its tests pass, and they still pass with its code broken."
		v.Weak = true
	default:
		v.Summary = strings.Join(weak, ", ") + " are only weakly proven: their tests pass, and they still pass with their code broken."
		v.Weak = true
	}
	for _, q := range m.Requirements {
		v.Reqs = append(v.Reqs, evFact{Name: q.ID, Value: q.Strength, Note: fmt.Sprintf("caught %d of %d changes", q.Killed, q.Mutants)})
		for _, id := range q.Survived {
			if mu := m.Mutant(id); mu != nil {
				v.Missed = append(v.Missed, q.ID+": "+mu.Describe())
			}
		}
	}
	return v
}

// shortHash cuts a "sha256:..." digest to something a person can compare.
func shortHash(h string) string {
	algo, hex, ok := strings.Cut(h, ":")
	if !ok {
		algo, hex = "", h
	}
	if len(hex) > 12 {
		hex = hex[:12]
	}
	if algo == "" {
		return hex
	}
	return algo + ":" + hex
}

func evidenceModel(r *run.Report, p *plan.Plan, dir string) evView {
	v := evView{
		Title: r.Plan.Title, Ticket: r.Plan.Ticket, Format: r.Format, Commit: short(r.Commit),
		When: r.StartedAt.UTC().Format("Jan 2, 2006 at 15:04 UTC"), Started: r.StartedAt.UTC().Format(time.RFC3339), Duration: dur(r.DurationMs), Status: r.Status,
		Passed: r.Summary.Passed, Failed: r.Summary.Failed, Skipped: r.Summary.Skipped, Errored: r.Summary.Errored,
	}
	if v.Title == "" && p != nil {
		v.Title = p.Title
	}
	if v.Title == "" {
		v.Title = "Test run"
	}
	v.Total = v.Passed + v.Failed + v.Errored + v.Skipped
	v.Verdict = verdict(v)
	v.Envs = envViews(r.Environment)
	v.Cost = costView(r.Usage)
	v.Mutation = mutationView(r.Mutation)
	clips := map[string]*evRecording{} // a scenario's own clip, shown in its section
	for _, rec := range r.Recordings {
		er := evRecording{Path: rec.Path, Note: rec.Note}
		if rec.Format == "gif" || rec.Format == "mp4" && rec.Kind == run.RecordUI {
			er.Src, _ = embedImage(dir, rec.Path)
			er.Video = rec.Format == "mp4"
			if er.Src == "" && rec.Bytes > maxShot {
				er.Note = strings.TrimSpace(er.Note + " It is too big to show in this page; open the file to watch it.")
			}
		}
		if rec.Scenario != "" {
			clips[rec.Scenario] = &er
			continue
		}
		v.Recordings = append(v.Recordings, er)
	}
	cards, data := replays(r, dir)
	v.Replays = data
	steps := map[string]plan.Step{}
	if p != nil {
		for _, sc := range p.Scenarios {
			for _, st := range sc.Steps {
				steps[st.ID] = st
			}
		}
	}
	// The setup blocks each scenario's steps came from, as emit recorded
	// them next to the tests: in the plan read back, or in proofstack.json.
	var groups []plan.Group
	if p != nil {
		groups = p.Groups
	}
	if len(groups) == 0 && dir != "" {
		if m, err := plan.ReadMeta(dir); err == nil {
			groups = m.Groups
		}
	}
	groupOf := map[string]map[string]*plan.Group{}
	for i := range groups {
		g := &groups[i]
		if groupOf[g.Scenario] == nil {
			groupOf[g.Scenario] = map[string]*plan.Group{}
		}
		for _, id := range g.Steps {
			groupOf[g.Scenario][id] = g
		}
	}
	for _, sc := range r.Scenarios {
		es := evScenario{Anchor: ScenarioAnchor(sc.ID), Title: sc.Title, Status: sc.Status, Duration: dur(sc.DurationMs), Total: len(sc.Steps), Clip: clips[sc.ID]}
		var stoppedBy, stoppedByName string // the last step in this scenario that failed
		for _, st := range sc.Steps {
			s := evStep{ID: st.ID, Name: st.Name, Status: st.Status, Duration: dur(st.DurationMs), Tries: st.Tries, Error: st.Error}
			if st.WaitedMs > 0 {
				s.Waited = dur(st.WaitedMs)
			}
			if s.Name == "" {
				s.Name = st.ID // never an empty, unclickable link
			}
			s.Replay = cards[st.ID]
			ps := steps[st.ID]
			switch {
			case ps.Request != nil:
				s.Method, s.URL = ps.Request.Method, ps.Request.URL
			case ps.UI != nil:
				s.Action, s.UI = ps.UI.Describe(), true
			case ps.App != nil:
				s.Action, s.UI, s.App = ps.App.Test, true, true
			case ps.CLI != nil:
				s.Command = commandLine(ps.CLI)
			case ps.Wait != nil && steps[ps.Wait.Step].CLI != nil:
				s.Command = commandLine(steps[ps.Wait.Step].CLI) // a wait shows the command it repeats
			}
			switch st.Status {
			case run.Passed:
				es.Passed++
			case run.Skipped:
				s.StoppedBy, s.StoppedByName = stoppedBy, stoppedByName
			case run.Failed, run.Errored:
				s.Open = true
				stoppedBy, stoppedByName = s.ID, s.Name
				v.Failures = append(v.Failures, evFailure{ID: st.ID, Name: s.Name, Scenario: sc.Title, Why: why(st)})
			}
			for i, e := range st.Expects {
				c := evCheck{What: checkName(e), Expected: value(e.Expected), Got: value(e.Actual), Status: e.Status, Message: e.Message}
				if (e.Status == run.Failed || e.Status == run.Errored) && (strings.Contains(e.Message, "\n") || len(e.Expected) == 0 && e.Message != "") {
					// The back end's own account, such as the Hurl assert as
					// written and what Hurl expected, under the check.
					c.Detail, c.Message = e.Message, ""
				}
				// Results come in the plan's order; check that this one lines up.
				if i < len(ps.Expect) && ps.Expect[i].Subject == e.Subject && ps.Expect[i].Op == e.Op {
					pe := ps.Expect[i]
					switch pe.Subject {
					case "element":
						c.What, c.Expected = plan.DescribeElementCheck(pe), ""
					case "native":
						c.What = "Code check"
					default:
						c.Not = pe.Not
					}
				}
				s.Checks = append(s.Checks, c)
			}
			for _, a := range st.Attachments {
				if src, ok := embedImage(dir, a.Path); ok {
					s.Shots = append(s.Shots, evShot{Name: a.Name, Src: src})
				} else {
					s.Files = append(s.Files, a.Name+": "+a.Path)
				}
			}
			for _, c := range st.Captures {
				if c.Masked {
					c.Value = run.Masked // never show a masked value, whatever the file holds
				}
				s.Captures = append(s.Captures, c)
			}
			if q := st.Query; q != nil {
				s.Query = queryView(q)
			} else if ps.SQL != nil {
				s.Query = &evQuery{Connection: ps.SQL.Connection, Text: ps.SQL.Query, Line: oneLineQuery(ps.SQL.Query), Write: ps.SQL.Write}
			} else if ps.Data != nil {
				text := sqlrun.Describe(*ps.Data)
				s.Query = &evQuery{Store: storeName(ps.Data.Store), Connection: ps.Data.Connection, Text: text, Line: oneLineQuery(text)}
			}
			if st.Speed != nil || ps.Speed != nil {
				s.Speed = speedView(st, ps.Speed)
			}
			if st.Live != nil || ps.Live != nil {
				s.Live = liveView(st.Live, ps.Live)
			}
			if st.Response != nil {
				resp := *st.Response
				resp.Body = prettyBody(resp.Body)
				resp.Stdout = prettyBody(resp.Stdout)
				s.Response = &resp
				s.BodyJSON, _ = jsonView(resp.Body)
				s.StdoutJSON, _ = jsonView(resp.Stdout)
			}
			es.Steps = append(es.Steps, s)
		}
		groupSteps(es.Steps, groupOf[sc.ID])
		v.Scenarios = append(v.Scenarios, es)
	}
	return v
}

// groupSteps marks where each setup block's run of steps starts and ends.
// A group is open when one of its steps failed or errored, so a failure in
// setup is never hidden.
func groupSteps(steps []evStep, of map[string]*plan.Group) {
	var cur *plan.Group
	var g *evGroup
	for i := range steps {
		next := of[steps[i].ID]
		if next != cur && g != nil {
			steps[i-1].GroupEnd = true
			g = nil
		}
		if next != nil && next != cur {
			g = &evGroup{Title: next.Title, Status: run.Passed}
			steps[i].GroupStart = g
		}
		cur = next
		if g == nil {
			continue
		}
		g.Total++
		switch steps[i].Status {
		case run.Passed:
			g.Passed++
		case run.Failed, run.Errored:
			g.Open, g.Status = true, steps[i].Status
		case run.Skipped:
			if g.Status == run.Passed {
				g.Status = run.Skipped
			}
		}
	}
	if g != nil {
		steps[len(steps)-1].GroupEnd = true
	}
}

// verdict sums up a run in one line: what passed, failed and was skipped.
func verdict(v evView) string {
	bad := v.Failed + v.Errored
	switch {
	case v.Total == 0 || v.Skipped == v.Total:
		return "No steps ran"
	case bad == 0 && v.Skipped == 0:
		return fmt.Sprintf("All %s passed", plural(v.Total, "step"))
	case bad == 0:
		return fmt.Sprintf("%d of %s passed, %d skipped", v.Passed, plural(v.Total, "step"), v.Skipped)
	}
	return fmt.Sprintf("%d of %s failed", bad, plural(v.Total, "step"))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// why says in one line what went wrong with a step.
func why(st run.Step) string {
	for _, e := range st.Expects {
		if e.Status == run.Failed || e.Status == run.Errored {
			if len(e.Expected) == 0 && e.Message != "" {
				// a native check: the back end's own words, on one line
				name := checkName(e)
				if e.Subject == "native" {
					name = "Code check"
				}
				return name + ": " + strings.ReplaceAll(e.Message, "\n", "; ")
			}
			got := value(e.Actual)
			if got == "" {
				got = "nothing"
			}
			want := value(e.Expected)
			if want == "" {
				want = "a value"
			}
			return fmt.Sprintf("%s: expected %s, got %s", checkName(e), want, got)
		}
	}
	if st.Error != "" {
		line, _, _ := strings.Cut(strings.TrimSpace(st.Error), "\n")
		return line
	}
	return st.Status
}

// checkName says what a check looked at, in plain words.
func checkName(e run.ExpectResult) string {
	var s string
	switch e.Subject {
	case "status":
		s = "Status"
	case "shown":
		s = e.Name
	case "header":
		s = "Header " + e.Name
	case "json":
		s = e.Path
	case "text":
		s = "Body"
	case "duration":
		s = "Duration"
	case "row_count":
		s = "Row count"
	case "rows":
		s = "Rows"
		if e.Path != "" {
			s += " " + e.Path
		}
		switch e.Op {
		case "match":
			return s + " include a match"
		case "absent":
			return s + " are absent"
		case "exists":
			return s + " exist"
		case "in_order":
			return s + " come in order"
		}
	case "row", "column":
		s = e.Path
		if s == "" {
			s = e.Subject
		}
		s = strings.ToUpper(s[:1]) + s[1:]
	default:
		s = e.Subject
		if e.Path != "" {
			s += " " + e.Path
		}
	}
	switch e.Op {
	case "", "equals":
	case "exists":
		s += " exists"
	default:
		s += " " + strings.ReplaceAll(e.Op, "_", " ")
	}
	return s
}

func value(b json.RawMessage) string {
	if len(b) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(b, &s) == nil && strings.HasPrefix(strings.TrimSpace(string(b)), `"`) {
		return `"` + s + `"`
	}
	return string(b)
}

// maxShot is the largest screenshot put into a page.
const maxShot = 5 << 20

// embedImage reads an attached picture as a data: URI. It reads only a file
// inside dir, named by a relative path, that is a PNG, JPEG, GIF or WebP
// picture no bigger than maxShot, so a run file can't pull other files from
// the machine into a page.
func embedImage(dir, path string) (template.URL, bool) {
	if dir == "" || !filepath.IsLocal(path) {
		return "", false
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, path))
	if err != nil {
		return "", false
	}
	if rel, err := filepath.Rel(root, full); err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	if fi, err := os.Stat(full); err != nil || !fi.Mode().IsRegular() {
		return "", false // a pipe or device would block the read
	}
	f, err := os.Open(full)
	if err != nil {
		return "", false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxShot+1))
	if err != nil || len(data) > maxShot {
		return "", false
	}
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "video/mp4":
		return template.URL("data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)), true
	}
	return "", false
}

func prettyBody(body string) string {
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(body), "", "  ") != nil {
		return body
	}
	return buf.String()
}

func dur(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return (time.Duration(ms) * time.Millisecond).String()
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// commandLine writes a command as a shell would take it, quoting each word
// that has spaces, quotes or other characters a shell treats specially.
func commandLine(c *plan.CLI) string {
	words := make([]string, 0, 1+len(c.Args))
	for _, w := range append([]string{c.Command}, c.Args...) {
		if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,+@%{}") == "" {
			words = append(words, w)
			continue
		}
		words = append(words, "'"+strings.ReplaceAll(w, "'", `'\''`)+"'")
	}
	return strings.Join(words, " ")
}

func queryView(q *run.Query) *evQuery {
	v := &evQuery{Store: storeName(q.Store), Connection: q.Connection, Text: q.Text, Line: oneLineQuery(q.Text), Params: q.Params, Write: q.Write,
		Columns: q.Columns, RowCount: q.RowCount, Truncated: q.Truncated}
	for i, r := range q.Rows {
		v.Rows = append(v.Rows, evRow{N: i, Cells: r})
	}
	return v
}

// liveView is a live step's messages for the page, each in its client's
// lane. More than four clients share lanes' width, so a name is on every
// message as well as at the head of its lane.
func liveView(l *run.Live, p *plan.Live) *evLive {
	v := &evLive{}
	if p != nil {
		v.Line, v.Does = sqlrun.LiveLine(*p), sqlrun.DescribeLive(*p)
	}
	if l == nil {
		return v
	}
	v.Lanes, v.Earlier, v.Truncated, v.Call = l.Clients, l.Earlier, l.Truncated, len(l.InCall) > 0
	lane := map[string]int{}
	for i, c := range l.Clients {
		lane[c] = i + 1
	}
	for i, m := range l.Messages {
		e := evMessage{N: i, Lane: lane[m.Client], At: fmt.Sprintf("%.3fs", float64(m.AtMs)/1000), Client: m.Client,
			Dir: m.Dir, Topic: m.Topic, Event: strings.ReplaceAll(m.Event, "_", " "), Body: m.Body, Cut: m.Cut}
		if m.Conn > 1 {
			e.Conn = m.Conn
		}
		switch m.Dir {
		case "in":
			e.Arrow, e.Event, e.Bad = "←", m.Event, m.Event == live.ChannelCrashed
			if slices.Contains(l.InCall, m.Client) {
				e.Event, e.Body = noticed(m)
			}
			if m.ReplyTo != "" {
				e.Event = "answer to " + m.ReplyTo
			}
		case "out":
			e.Arrow, e.Event = "→", m.Event
			if slices.Contains(l.InCall, m.Client) && m.Event == "play" {
				var p struct{ Tone, Ms int }
				if json.Unmarshal([]byte(m.Body), &p) == nil {
					e.Event, e.Body = "plays", fmt.Sprintf("a %d Hz tone for %s", p.Tone, dur(int64(p.Ms)))
				}
			}
		default:
			e.Arrow = "●"
			switch m.Event {
			case "refused", "join_refused":
				e.Bad = true
			case "closed", "dropped":
				e.Bad = !strings.Contains(m.Body, `"by":"client"`)
				if !e.Bad {
					e.Body = ""
				}
			}
		}
		v.Rows = append(v.Rows, e)
	}
	return v
}

// noticed puts what a participant noticed in a call into words.
func noticed(m run.Message) (event, body string) {
	var p struct {
		Who, Kind, Text string
		Tone            int
		Ms              int64
		Final           *bool
	}
	if json.Unmarshal([]byte(m.Body), &p) != nil || p.Who == "" {
		return m.Event, m.Body
	}
	switch m.Event {
	case "joined", "left":
		body = p.Who + " " + m.Event
		if p.Kind != "" {
			body += " (" + p.Kind + ")"
		}
		return "", body
	case "heard":
		if p.Tone == 0 {
			return "heard " + p.Who, "a sound that isn't a tone"
		}
		return "heard " + p.Who, fmt.Sprintf("%d Hz tone", p.Tone)
	case "quiet":
		return "", p.Who + " went quiet after " + dur(p.Ms)
	case "caption", "text":
		if p.Final != nil && !*p.Final {
			return "caption so far, " + p.Who, p.Text
		}
		return m.Event + ", " + p.Who, p.Text
	}
	return m.Event, m.Body
}

// speedNames are a speed step's subjects in words, with their unit.
var speedNames = map[string][2]string{
	"p50": {"Half of them within", "ms"}, "p95": {"95 in 100 within", "ms"}, "p99": {"99 in 100 within", "ms"},
	"mean": {"Average", "ms"}, "max": {"Slowest", "ms"}, "error_rate": {"Share that failed", ""}, "per_second": {"Done per second", ""},
}

// speedNumber writes a measured number with its unit, short enough to scan.
func speedNumber(subject string, v float64) string {
	digits := 1
	switch {
	case subject == "error_rate":
		digits = 3
	case v < 10:
		digits = 2
	case v >= 1000:
		digits = 0
	}
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if u := speedNames[subject][1]; u != "" {
		s += " " + u
	}
	return s
}

// speedView is a speed step's numbers for the page.
func speedView(st run.Step, p *plan.Speed) *evSpeed {
	v := &evSpeed{}
	if p != nil {
		v.Line = sqlrun.DescribeSpeed(*p)
	}
	if st.Speed == nil {
		return v
	}
	v.Noisy, v.FirstError = st.Speed.Noisy, st.Speed.FirstError
	for i := range st.Speed.Rounds {
		v.Heads = append(v.Heads, fmt.Sprintf("Round %d", i+1))
	}
	words := map[string]string{"at_most": "at most", "less_than": "under", "at_least": "at least", "greater_than": "over"}
	for _, e := range st.Expects {
		var limit, got float64
		if json.Unmarshal(e.Expected, &limit) != nil {
			continue
		}
		l := evLimit{Name: speedNames[e.Subject][0], Limit: words[e.Op] + " " + speedNumber(e.Subject, limit), OK: e.Status == run.Passed}
		if json.Unmarshal(e.Actual, &got) == nil {
			l.Got = speedNumber(e.Subject, got)
			if (e.Op == "at_most" || e.Op == "less_than") && limit > 0 {
				l.Bar, l.Fill = true, int(min(100, 100*got/limit))
			}
		}
		for _, r := range st.Speed.Rounds {
			n, ok := r.Value(e.Subject)
			if !ok {
				l.Rounds = append(l.Rounds, evRoundCell{Text: "too few"})
				continue
			}
			l.Rounds = append(l.Rounds, evRoundCell{Text: speedNumber(e.Subject, n), OK: expect.Check(e.Op, e.Expected, false, n).Passed})
		}
		v.Limits = append(v.Limits, l)
	}
	for _, s := range plan.SpeedSubjects {
		row := evSpeedRow{Name: speedNames[s][0]}
		any := false
		for _, r := range st.Speed.Rounds {
			n, ok := r.Value(s)
			cell := ""
			if ok {
				cell, any = speedNumber(s, n), true
			}
			row.Cells = append(row.Cells, cell)
		}
		if any {
			v.Rows = append(v.Rows, row)
		}
	}
	return v
}

// storeName is a data step's store as the page names it.
func storeName(s string) string {
	switch s {
	case "":
		return ""
	case "redis":
		return "Redis"
	case "aerospike":
		return "Aerospike"
	case "pulsar":
		return "Pulsar"
	case "wiremock":
		return "WireMock"
	}
	return s
}

// oneLineQuery is a query squeezed onto one short line for a step's summary.
func oneLineQuery(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if r := []rune(q); len(r) > 90 {
		q = string(r[:89]) + "…"
	}
	return q
}

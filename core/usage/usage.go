// Package usage records what a PR cost to build (HONEY-238): the models an
// agent ran, their token counts and the session time, read from the agent's
// own session logs, beside the PR's billable CI minutes.
//
// Nothing here is estimated. Token counts come only from the usage blocks
// the model API returned and the agent runtime wrote to its log. When a log
// has no such block, or there is no log at all, the count is left out and
// named in Unknown.
package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/schema"
)

// Schema names the usage file format.
const Schema = "proofstack.usage/v1"

// Tokens are token counts as the model API reported them.
type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

func (t *Tokens) add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.CacheRead += o.CacheRead
	t.CacheWrite += o.CacheWrite
}

// Total is every token the calls used, cached or not.
func (t Tokens) Total() int64 { return t.Input + t.Output + t.CacheRead + t.CacheWrite }

// ModelUse is one model's share of the work.
type ModelUse struct {
	Model  string `json:"model"`
	Calls  int    `json:"calls"`
	Tokens Tokens `json:"tokens"`
}

// Session is one agent session's work on the branch. A session that
// switched branches counts only the stretches spent on this one: Seconds
// adds the gaps between its lines that were both on the branch.
type Session struct {
	ID      string     `json:"id"`
	Started time.Time  `json:"started"`
	Ended   time.Time  `json:"ended"`
	Seconds int64      `json:"seconds"`
	Calls   int        `json:"calls"`
	Models  []ModelUse `json:"models,omitempty"`
	// Measured is false when the log names model calls but holds no token
	// counts for some of them; those calls are counted, their tokens not.
	Measured bool `json:"measured"`
}

// CI is the PR's billable CI time, as scripts/actions-cost --pr --json
// reported it.
type CI struct {
	Minutes int     `json:"minutes"`
	Runs    int     `json:"runs"`
	Rate    float64 `json:"rate"` // dollars per minute the estimate used
	Cost    float64 `json:"cost"` // estimated, at Rate
}

// Record is one branch's (one PR's) usage.
type Record struct {
	Schema      string    `json:"schema"`
	Project     string    `json:"project,omitempty"`
	Branch      string    `json:"branch"`
	PR          int       `json:"pr,omitempty"`
	Ticket      string    `json:"ticket,omitempty"`
	CollectedAt time.Time `json:"collected_at"`
	Source      string    `json:"source,omitempty"` // where the logs were read
	Sessions    []Session `json:"sessions"`
	// Models and Tokens total the sessions. Tokens is left out when no
	// session had a token count, so a missing number never reads as zero.
	Models  []ModelUse `json:"models,omitempty"`
	Tokens  *Tokens    `json:"tokens,omitempty"`
	Seconds int64      `json:"seconds"`
	CI      *CI        `json:"ci,omitempty"`
	// Unknown names what couldn't be measured.
	Unknown []string `json:"unknown,omitempty"`
}

// Options say which logs to read and for which branch.
type Options struct {
	Logs    string   // folder of agent session logs, read recursively
	Branch  string   // the PR's branch
	Cwd     []string // when set, keep only log lines from these folders or below
	Project string
	PR      int
	Ticket  string // default: the first KEY-123 in the branch name
	Now     time.Time
}

// logLine is the part of a session log line this package reads. It matches
// the JSON Lines transcripts Claude Code writes: one object per line, the
// model's replies with their usage blocks as written by the API.
type logLine struct {
	Type      string    `json:"type"`
	SessionID string    `json:"sessionId"`
	GitBranch string    `json:"gitBranch"`
	Cwd       string    `json:"cwd"`
	Timestamp time.Time `json:"timestamp"`
	RequestID string    `json:"requestId"`
	UUID      string    `json:"uuid"`
	Message   *struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

var ticketRE = regexp.MustCompile(`(?i)\b([a-z][a-z0-9]*-[0-9]+)\b`)

// TicketOf finds a ticket key such as HONEY-238 in a branch name.
func TicketOf(branch string) string {
	for _, part := range strings.FieldsFunc(branch, func(r rune) bool { return r == '/' || r == '_' }) {
		if m := ticketRE.FindStringSubmatch(part); m != nil {
			return strings.ToUpper(m[1])
		}
	}
	return ""
}

type sessAcc struct {
	s      Session
	models map[string]*ModelUse
}

// mark is one log line's time and whether it was on the branch, used to
// count only the stretches of a session spent on the branch.
type mark struct {
	at time.Time
	on bool
}

// collector holds what the walk has read so far. seen spans every log,
// because resuming a session copies its earlier messages into a new file.
type collector struct {
	o        Options
	sessions map[string]*sessAcc
	marks    map[string][]mark
	seen     map[string]bool
}

// Collect reads every .jsonl log under o.Logs and totals the lines on
// o.Branch. A model reply written as several lines (one per content block)
// is counted once, by its message id.
func Collect(o Options) (*Record, error) {
	if o.Branch == "" {
		return nil, fmt.Errorf("no branch given")
	}
	r := &Record{Schema: Schema, Project: o.Project, Branch: o.Branch, PR: o.PR, Ticket: o.Ticket, CollectedAt: o.Now.UTC(), Source: o.Logs, Sessions: []Session{}}
	if r.Ticket == "" {
		r.Ticket = TicketOf(o.Branch)
	}
	if r.CollectedAt.IsZero() {
		r.CollectedAt = time.Now().UTC()
	}
	c := &collector{o: o, sessions: map[string]*sessAcc{}, marks: map[string][]mark{}, seen: map[string]bool{}}
	info, err := os.Stat(o.Logs)
	if err != nil || !info.IsDir() {
		r.Unknown = append(r.Unknown, fmt.Sprintf("model usage: no agent session logs at %s", o.Logs))
		r.finish()
		return r, nil
	}
	err = filepath.WalkDir(o.Logs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable folder holds nothing we can count
		}
		if d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		return c.readLog(path)
	})
	if err != nil {
		return nil, err
	}
	sessions := c.sessions
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		a := sessions[id]
		for _, m := range a.models {
			a.s.Models = append(a.s.Models, *m)
		}
		sortModels(a.s.Models)
		a.s.Seconds = onBranchSeconds(c.marks[id])
		r.Sessions = append(r.Sessions, a.s)
	}
	sort.SliceStable(r.Sessions, func(i, j int) bool { return r.Sessions[i].Started.Before(r.Sessions[j].Started) })
	if len(r.Sessions) == 0 {
		where := ""
		if len(o.Cwd) > 0 {
			where = " from " + strings.Join(o.Cwd, ", ")
		}
		r.Unknown = append(r.Unknown, fmt.Sprintf("model usage: no agent session logs for branch %s%s under %s", o.Branch, where, o.Logs))
	}
	r.finish()
	return r, nil
}

func (c *collector) readLog(path string) error {
	o := c.o
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var l logLine
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Timestamp.IsZero() || l.GitBranch == "" {
			continue
		}
		id := l.SessionID
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), ".jsonl")
		}
		on := l.GitBranch == o.Branch && (len(o.Cwd) == 0 || under(l.Cwd, o.Cwd))
		c.marks[id] = append(c.marks[id], mark{at: l.Timestamp, on: on})
		if !on {
			continue
		}
		a := c.sessions[id]
		if a == nil {
			a = &sessAcc{s: Session{ID: id, Started: l.Timestamp, Ended: l.Timestamp, Measured: true}, models: map[string]*ModelUse{}}
			c.sessions[id] = a
		}
		if l.Timestamp.Before(a.s.Started) {
			a.s.Started = l.Timestamp
		}
		if l.Timestamp.After(a.s.Ended) {
			a.s.Ended = l.Timestamp
		}
		m := l.Message
		if l.Type != "assistant" || m == nil || m.Model == "" || strings.HasPrefix(m.Model, "<") {
			continue // not a model call; "<synthetic>" replies made no call
		}
		key := m.ID
		if key == "" {
			key = l.RequestID
		}
		if key == "" {
			key = l.UUID
		}
		if key != "" {
			if c.seen[key] {
				continue
			}
			c.seen[key] = true
		}
		a.s.Calls++
		mu := a.models[m.Model]
		if mu == nil {
			mu = &ModelUse{Model: m.Model}
			a.models[m.Model] = mu
		}
		mu.Calls++
		if m.Usage == nil {
			a.s.Measured = false
			continue
		}
		mu.Tokens.add(Tokens{Input: m.Usage.Input, Output: m.Usage.Output, CacheRead: m.Usage.CacheRead, CacheWrite: m.Usage.CacheWrite})
	}
	return nil
}

// onBranchSeconds adds up the gaps between a session's lines where both
// lines were on the branch, so time spent on another branch, or in another
// repo, isn't counted here as well.
func onBranchSeconds(ms []mark) int64 {
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].at.Before(ms[j].at) })
	var secs int64
	for i := 1; i < len(ms); i++ {
		if ms[i-1].on && ms[i].on {
			secs += int64(ms[i].at.Sub(ms[i-1].at).Seconds())
		}
	}
	return secs
}

func under(dir string, roots []string) bool {
	for _, r := range roots {
		r = strings.TrimRight(r, "/")
		if dir == r || strings.HasPrefix(dir, r+"/") {
			return true
		}
	}
	return false
}

// finish totals the sessions into the record.
func (r *Record) finish() {
	models := map[string]*ModelUse{}
	var tok Tokens
	measured := false
	r.Seconds = 0
	for _, s := range r.Sessions {
		r.Seconds += s.Seconds
		for _, m := range s.Models {
			mu := models[m.Model]
			if mu == nil {
				mu = &ModelUse{Model: m.Model}
				models[m.Model] = mu
			}
			mu.Calls += m.Calls
			mu.Tokens.add(m.Tokens)
			tok.add(m.Tokens)
			if m.Tokens.Total() > 0 {
				measured = true
			}
		}
		if s.Measured && s.Calls > 0 {
			measured = true
		}
		if !s.Measured {
			r.addUnknown(fmt.Sprintf("tokens for some model calls in session %s: its log has no usage block for them", s.ID))
		}
	}
	r.Models = nil
	for _, m := range models {
		r.Models = append(r.Models, *m)
	}
	sortModels(r.Models)
	r.Tokens = nil
	if measured {
		t := tok
		r.Tokens = &t
	}
	if r.CI == nil {
		r.addUnknown("CI minutes: not added (pass --ci with scripts/actions-cost --pr N --json)")
	} else {
		r.dropUnknown("CI minutes")
	}
}

func (r *Record) addUnknown(s string) {
	for _, u := range r.Unknown {
		if u == s {
			return
		}
	}
	r.Unknown = append(r.Unknown, s)
}

func (r *Record) dropUnknown(prefix string) {
	out := r.Unknown[:0]
	for _, u := range r.Unknown {
		if !strings.HasPrefix(u, prefix) {
			out = append(out, u)
		}
	}
	r.Unknown = out
	if len(r.Unknown) == 0 {
		r.Unknown = nil
	}
}

// SetCI adds the PR's CI minutes, read from scripts/actions-cost --json.
func (r *Record) SetCI(c *CI) {
	r.CI = c
	r.finish()
}

func sortModels(ms []ModelUse) {
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].Tokens.Total() != ms[j].Tokens.Total() {
			return ms[i].Tokens.Total() > ms[j].Tokens.Total()
		}
		return ms[i].Model < ms[j].Model
	})
}

// ReadCI reads scripts/actions-cost --pr N --json output.
func ReadCI(b []byte) (*CI, error) {
	var raw struct {
		Minutes *int     `json:"minutes"`
		Runs    int      `json:"runs"`
		Rate    float64  `json:"rate"`
		Cost    *float64 `json:"cost"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	if raw.Minutes == nil {
		return nil, fmt.Errorf("no \"minutes\" in it")
	}
	c := &CI{Minutes: *raw.Minutes, Runs: raw.Runs, Rate: raw.Rate}
	if raw.Cost != nil {
		c.Cost = *raw.Cost
	} else {
		c.Cost = float64(c.Minutes) * c.Rate
	}
	return c, nil
}

// Check reports what makes a usage file unusable.
func Check(r *Record) []schema.Error {
	var errs []schema.Error
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	if r.Schema != Schema {
		add("$.schema", fmt.Sprintf("schema is %q, not %q", r.Schema, Schema), fmt.Sprintf("set \"schema\": %q", Schema))
	}
	if r.Branch == "" {
		add("$.branch", "no branch", "write the file with proofstack usage collect")
	}
	for i, s := range r.Sessions {
		if s.ID == "" {
			add(fmt.Sprintf("$.sessions[%d].id", i), "a session has no id", "give each session the id from its log")
		}
	}
	return errs
}

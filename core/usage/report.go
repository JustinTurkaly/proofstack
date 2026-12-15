package usage

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Ways to group a report.
const (
	ByPR      = "pr"
	ByTicket  = "ticket"
	ByDay     = "day"
	ByProject = "project"
)

// Group is one row of a report: the usage of every record (or, by day,
// every session) that shares a key.
type Group struct {
	Key      string     `json:"key"`
	PRs      []string   `json:"prs,omitempty"` // the branches or PR numbers in it
	Sessions int        `json:"sessions"`
	Calls    int        `json:"calls"`
	Seconds  int64      `json:"seconds"`
	Models   []ModelUse `json:"models,omitempty"`
	Tokens   *Tokens    `json:"tokens,omitempty"` // left out when nothing in the group was measured
	// CI minutes and cost belong to a PR, not a day, so a day has none.
	CIMinutes *int     `json:"ci_minutes,omitempty"`
	CICost    *float64 `json:"ci_cost,omitempty"`
	// TokensPartial and CIPartial mark totals that leave out what couldn't
	// be measured; Unknown names it.
	TokensPartial bool     `json:"tokens_partial,omitempty"`
	CIPartial     bool     `json:"ci_partial,omitempty"`
	Unknown       []string `json:"unknown,omitempty"`
}

// Report totals records by one key.
type Report struct {
	By     string  `json:"by"`
	Groups []Group `json:"groups"`
	Total  Group   `json:"total"`
}

// Latest keeps the newest record for each project and branch, so
// collecting a branch twice doesn't count it twice.
func Latest(rs []*Record) []*Record {
	best := map[string]*Record{}
	var keys []string
	for _, r := range rs {
		k := r.Project + "\x00" + r.Branch
		if b, ok := best[k]; !ok || r.CollectedAt.After(b.CollectedAt) {
			if !ok {
				keys = append(keys, k)
			}
			best[k] = r
		}
	}
	out := make([]*Record, 0, len(keys))
	for _, k := range keys {
		out = append(out, best[k])
	}
	return out
}

// Label names a record's PR: its number when known, else its branch.
func (r *Record) Label() string {
	if r.PR > 0 {
		return fmt.Sprintf("#%d", r.PR)
	}
	return r.Branch
}

type groupAcc struct {
	g        Group
	models   map[string]*ModelUse
	tok      Tokens
	measured bool
	ci       bool
	ciMin    int
	ciCost   float64
	prs      map[string]bool
}

func (a *groupAcc) addSession(r *Record, s Session) {
	if !s.Measured {
		a.g.TokensPartial = true
		a.addUnknown(fmt.Sprintf("tokens for some model calls on %s (session %s)", r.Label(), s.ID))
	}
	a.g.Sessions++
	a.g.Calls += s.Calls
	a.g.Seconds += s.Seconds
	for _, m := range s.Models {
		mu := a.models[m.Model]
		if mu == nil {
			mu = &ModelUse{Model: m.Model}
			a.models[m.Model] = mu
		}
		mu.Calls += m.Calls
		mu.Tokens.add(m.Tokens)
		a.tok.add(m.Tokens)
	}
	if s.Calls > 0 && s.Measured || s.Models != nil && hasTokens(s.Models) {
		a.measured = true
	}
}

func hasTokens(ms []ModelUse) bool {
	for _, m := range ms {
		if m.Tokens.Total() > 0 {
			return true
		}
	}
	return false
}

func (a *groupAcc) addUnknown(u string) {
	for _, x := range a.g.Unknown {
		if x == u {
			return
		}
	}
	a.g.Unknown = append(a.g.Unknown, u)
}

func (a *groupAcc) addRecord(r *Record, withCI bool) {
	if !a.prs[r.Label()] {
		a.prs[r.Label()] = true
		a.g.PRs = append(a.g.PRs, r.Label())
	}
	if !withCI {
		return
	}
	if r.CI != nil {
		a.ci = true
		a.ciMin += r.CI.Minutes
		a.ciCost += r.CI.Cost
	} else {
		a.g.CIPartial = true
		a.addUnknown("CI minutes for " + r.Label())
	}
	if len(r.Sessions) == 0 {
		a.addUnknown("model usage for " + r.Label())
	}
}

func (a *groupAcc) done() Group {
	g := a.g
	for _, m := range a.models {
		g.Models = append(g.Models, *m)
	}
	sortModels(g.Models)
	if a.measured {
		t := a.tok
		g.Tokens = &t
	}
	if a.ci {
		m, c := a.ciMin, round2(a.ciCost)
		g.CIMinutes, g.CICost = &m, &c
	}
	return g
}

func round2(f float64) float64 { return float64(int64(f*100+0.5)) / 100 }

func newAcc(key string) *groupAcc {
	return &groupAcc{g: Group{Key: key}, models: map[string]*ModelUse{}, prs: map[string]bool{}}
}

// Totals groups records by pr, ticket, day or project. By day, each
// session goes to the day it started in loc.
func Totals(rs []*Record, by string, loc *time.Location) (*Report, error) {
	if loc == nil {
		loc = time.UTC
	}
	switch by {
	case ByPR, ByTicket, ByDay, ByProject:
	default:
		return nil, fmt.Errorf("can't group by %q: use pr, ticket, day or project", by)
	}
	rs = Latest(rs)
	groups := map[string]*groupAcc{}
	var order []string
	get := func(k string) *groupAcc {
		a := groups[k]
		if a == nil {
			a = newAcc(k)
			groups[k] = a
			order = append(order, k)
		}
		return a
	}
	total := newAcc("total")
	for _, r := range rs {
		total.addRecord(r, by != ByDay)
		for _, s := range r.Sessions {
			total.addSession(r, s)
		}
		if by == ByDay {
			for _, s := range r.Sessions {
				a := get(s.Started.In(loc).Format("2006-01-02"))
				a.addRecord(r, false)
				a.addSession(r, s)
			}
			continue
		}
		var k string
		switch by {
		case ByPR:
			k = r.Label()
		case ByTicket:
			k = r.Ticket
			if k == "" {
				k = "no ticket"
			}
		case ByProject:
			k = r.Project
			if k == "" {
				k = "no project"
			}
		}
		a := get(k)
		a.addRecord(r, true)
		for _, s := range r.Sessions {
			a.addSession(r, s)
		}
	}
	sort.Strings(order)
	rep := &Report{By: by, Groups: []Group{}}
	for _, k := range order {
		rep.Groups = append(rep.Groups, groups[k].done())
	}
	rep.Total = total.done()
	return rep, nil
}

// Duration says a number of seconds the way a person would.
func Duration(secs int64) string {
	d := time.Duration(secs) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", secs)
}

// Count prints a token count with thousands separators.
func Count(n int64) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func tokenLine(t Tokens) string {
	return fmt.Sprintf("%s in, %s out, %s cache read, %s cache write", Count(t.Input), Count(t.Output), Count(t.CacheRead), Count(t.CacheWrite))
}

// partial says when some calls' tokens weren't in the logs.
func (r *Record) partial() string {
	for _, s := range r.Sessions {
		if !s.Measured {
			return " (measured calls only)"
		}
	}
	return ""
}

// Partial is true when some calls' tokens weren't in the logs.
func (r *Record) Partial() bool { return r.partial() != "" }

// Markdown writes a record as the "Agent usage" lines of a PR description.
func Markdown(r *Record) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- **Branch:** %s", r.Branch)
	if r.Ticket != "" {
		fmt.Fprintf(&b, " (%s)", r.Ticket)
	}
	b.WriteString("\n")
	if len(r.Sessions) > 0 {
		calls := 0
		for _, s := range r.Sessions {
			calls += s.Calls
		}
		fmt.Fprintf(&b, "- **Sessions:** %d, %s of session time, %d model calls\n", len(r.Sessions), Duration(r.Seconds), calls)
		for _, m := range r.Models {
			fmt.Fprintf(&b, "- **%s:** %d calls, %s tokens\n", m.Model, m.Calls, tokenLine(m.Tokens))
		}
	}
	if r.Tokens != nil {
		fmt.Fprintf(&b, "- **Tokens in all:** %s%s\n", Count(r.Tokens.Total()), r.partial())
	}
	if r.CI != nil {
		fmt.Fprintf(&b, "- **CI:** %d billable minutes over %d runs, about $%.2f at $%g/min\n", r.CI.Minutes, r.CI.Runs, r.CI.Cost, r.CI.Rate)
	}
	for _, u := range r.Unknown {
		fmt.Fprintf(&b, "- **Unknown:** %s\n", u)
	}
	b.WriteString("\nRead from the agent's own session logs by `proofstack usage collect`; nothing is estimated.\n")
	return b.String()
}

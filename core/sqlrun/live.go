package sqlrun

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/live"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Limits on what a run keeps of a live step's messages. Checks see them all.
const (
	MaxMessages = 200
	MaxBody     = 500
)

// Live is a scenario's live clients, and how much of what they said is
// already in the run.
type Live struct {
	session *live.Session
	shown   int
}

// NewLive starts a scenario's clients: none yet.
func NewLive() *Live { return &Live{session: live.New()} }

// Close ends every connection still open.
func (l *Live) Close() { l.session.Close() }

// Step runs a live step: its actions in order, then a listen, then its
// checks, which wait for messages until they pass or the step's time runs
// out. Checks see every message since the scenario began; the run keeps the
// ones since the step before.
func (l *Live) Step(ctx context.Context, st plan.Step, vars map[string]string, mask *run.Masker) (out run.Step, captured map[string]string) {
	out = run.Step{ID: st.ID, Name: st.Name}
	start := time.Now()
	defer func() {
		out.Live = l.timeline(mask)
		out.DurationMs = time.Since(start).Milliseconds()
	}()
	if st.Live == nil {
		out.Status, out.Error = run.Errored, "a live step needs a live field"
		return out, nil
	}
	timeout := time.Duration(st.Live.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = plan.DefaultLiveTimeoutMs * time.Millisecond
	}
	expects, captures, err := fillChecks(st, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(err.Error())
		return out, nil
	}
	for _, a := range st.Live.Actions {
		a, err := fillAction(a, vars, mask)
		if err == nil {
			err = l.session.Do(ctx, a, timeout)
		}
		if err != nil {
			// Say first why the client was gone, when the server ended it.
			out.Status, out.Error = run.Errored, mask.Text(problemText(l.session.TakeProblems(), nil, err.Error()))
			return out, nil
		}
	}
	if st.Live.ListenMs > 0 {
		sleep(ctx, time.Duration(st.Live.ListenMs)*time.Millisecond)
	}
	checked := st
	checked.Expect, checked.Capture = expects, captures
	deadline, checkStart, seen := time.Now().Add(timeout), time.Now(), -1
	for {
		recs := l.session.Records()
		if len(recs) != seen {
			seen = len(recs)
			out.Error, out.Expects, out.Captures, captured = "", nil, nil, nil
			captured = check(&out, checked, l.rows(recs, mask), mask)
		}
		if out.Status == run.Passed || ctx.Err() != nil || !time.Now().Before(deadline) {
			break
		}
		sleep(ctx, 10*time.Millisecond)
	}
	if out.Status != run.Passed {
		out.WaitedMs = time.Since(checkStart).Milliseconds()
	}
	if l.session.Overflowed() {
		out.Status, out.Error = run.Errored, tooMany
		return out, nil
	}
	// A client the server refused or cut off fails the step, unless one of
	// its checks is about that.
	if text := problemText(l.session.TakeProblems(), expects, out.Error); text != "" {
		if out.Status == run.Passed {
			out.Status = run.Failed
		}
		out.Error = mask.Text(text)
		return out, nil
	}
	if out.Status != run.Passed && ctx.Err() != nil {
		out.Error = "the run was stopped: " + ctx.Err().Error()
	}
	return out, captured
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// problemText puts what went wrong with the clients in front of err,
// leaving out what the step's checks name.
func problemText(ps []live.Problem, expects []plan.Expect, err string) string {
	var lines []string
	for _, p := range ps {
		if !names(expects, p) {
			lines = append(lines, p.Text)
		}
	}
	if err != "" {
		lines = append(lines, err)
	}
	return strings.Join(lines, "\n")
}

// names says whether a check is about a problem: it names the problem's
// event, and the record that tells of it is one the check looks for. A
// check on another topic, client or reason doesn't excuse it.
func names(expects []plan.Expect, p live.Problem) bool {
	fields := jsonReady(p.Record.Fields())
	for _, e := range expects {
		if e.Subject != "rows" || e.Not || len(fieldDiffs(fields, e.Where)) > 0 {
			continue
		}
		_, about := e.Where["event"]
		switch e.Op {
		case "exists":
			if about {
				return true
			}
		case "count":
			if about && !zero(e.Value) {
				return true
			}
		case "match", "in_order":
			var list []map[string]json.RawMessage
			var one map[string]json.RawMessage
			if json.Unmarshal(e.Value, &one) == nil {
				list = append(list, one)
			} else {
				_ = json.Unmarshal(e.Value, &list)
			}
			for _, want := range list {
				_, named := want["event"]
				if (about || named) && len(fieldDiffs(fields, want)) == 0 {
					return true
				}
			}
		}
	}
	return false
}

func zero(v json.RawMessage) bool {
	var n float64
	return json.Unmarshal(v, &n) == nil && n == 0
}

// rows lays the messages out for the step's checks, and hides the values
// of fields named like secrets, however deep in a message they are.
func (l *Live) rows(recs []live.Record, mask *run.Masker) *Rows {
	list := make([]Record, len(recs))
	for i, r := range recs {
		list[i] = r.Fields()
	}
	hideSecrets(recs, mask)
	rows := recordRows(list)
	// A check on a column no message has had yet waits for one, rather
	// than failing for want of the column.
	for _, c := range []string{"client", "conn", "dir", "topic", "event", "reply_to", "payload"} {
		if indexOf(rows.Columns, c) < 0 {
			rows.Columns = append(rows.Columns, c)
			for i := range rows.Values {
				rows.Values[i] = append(rows.Values[i], nil)
			}
		}
	}
	return rows
}

// hideSecrets adds the values of secret-named fields in the messages to
// the mask. A client's own name stays readable even when a message repeats
// it under such a field, or its lane would lose its heading.
func hideSecrets(recs []live.Record, mask *run.Masker) {
	clients := map[string]bool{}
	for _, r := range recs {
		clients[r.Client] = true
	}
	for _, r := range recs {
		addSecretFields(r.Payload, clients, mask)
	}
}

func addSecretFields(v any, clients map[string]bool, mask *run.Masker) {
	switch x := v.(type) {
	case map[string]any:
		for k, f := range x {
			switch f.(type) {
			case map[string]any, []any:
				addSecretFields(f, clients, mask)
			case nil, bool:
			default:
				if run.SecretName(k) && !clients[Text(f)] {
					mask.AddNumber(Text(f))
				}
			}
		}
	case []any:
		for _, f := range x {
			addSecretFields(f, clients, mask)
		}
	}
}

// timeline is what the run keeps: the messages since the last live step.
func (l *Live) timeline(mask *run.Masker) *run.Live {
	recs := l.session.Records()
	hideSecrets(recs, mask)
	t := &run.Live{Earlier: l.shown, InCall: l.session.InCall()}
	seen := map[string]bool{}
	for _, r := range recs {
		if !seen[r.Client] {
			seen[r.Client] = true
			t.Clients = append(t.Clients, r.Client)
		}
	}
	for i, r := range recs[l.shown:] {
		if i >= MaxMessages {
			t.Truncated = true
			break
		}
		m := run.Message{AtMs: r.At.Milliseconds(), Client: r.Client, Conn: r.Conn, Dir: r.Dir,
			Topic: mask.Text(r.Topic), Event: mask.Text(r.Event), ReplyTo: mask.Text(r.ReplyTo)}
		if r.Payload != nil {
			b := Text(r.Payload)
			if rs := []rune(b); len(rs) > MaxBody {
				b, m.Cut = mask.Cut(string(rs[:MaxBody])), true
			} else {
				b = mask.Text(b)
			}
			m.Body = b
		}
		t.Messages = append(t.Messages, m)
	}
	l.shown = len(recs)
	return t
}

// fillAction puts {{vars}} into an action, and hides the values it sends
// under names that look like secrets.
func fillAction(a plan.LiveAction, vars map[string]string, mask *run.Masker) (plan.LiveAction, error) {
	f := filler{vars: vars}
	a.URL, a.Topic, a.Event, a.Text = f.text(a.URL), f.text(a.Topic), f.text(a.Event), f.text(a.Text)
	pairs := func(ps []plan.Pair) []plan.Pair {
		out := make([]plan.Pair, len(ps))
		for i, p := range ps {
			out[i] = plan.Pair{Name: p.Name, Value: f.text(p.Value)}
			if run.SecretName(p.Name) {
				mask.Add(out[i].Value)
			}
		}
		return out
	}
	a.Headers, a.Query = pairs(a.Headers), pairs(a.Query)
	if len(a.Payload) > 0 {
		a.Payload = f.json(a.Payload)
	}
	if f.unset != "" {
		return a, fmt.Errorf("%s's %s uses {{%s}}, which no var or earlier capture set", a.Client, a.Do, f.unset)
	}
	return a, nil
}

// fillChecks puts {{vars}} into a live step's expects and captures, so a
// check can look for an id an earlier step captured.
func fillChecks(st plan.Step, vars map[string]string) ([]plan.Expect, []plan.Capture, error) {
	f := filler{vars: vars}
	where := func(w map[string]json.RawMessage) map[string]json.RawMessage {
		if w == nil {
			return nil
		}
		out := map[string]json.RawMessage{}
		for k, v := range w {
			out[k] = f.json(v)
		}
		return out
	}
	es := append([]plan.Expect(nil), st.Expect...)
	for i := range es {
		if len(es[i].Value) > 0 {
			es[i].Value = f.json(es[i].Value)
		}
		es[i].Where = where(es[i].Where)
	}
	cs := append([]plan.Capture(nil), st.Capture...)
	for i := range cs {
		cs[i].Where = where(cs[i].Where)
	}
	if f.unset != "" {
		return nil, nil, fmt.Errorf("a check uses {{%s}}, which no var or earlier capture set", f.unset)
	}
	return es, cs, nil
}

// filler puts vars into text, and remembers the first one that isn't set.
type filler struct {
	vars  map[string]string
	unset string
}

func (f *filler) text(s string) string {
	return reVar.ReplaceAllStringFunc(s, func(m string) string {
		name := reVar.FindStringSubmatch(m)[1]
		v, ok := f.vars[name]
		if !ok && f.unset == "" {
			f.unset = name
		}
		return v
	})
}

// json fills the strings inside a JSON value, so a var's quotes can't
// break it.
func (f *filler) json(raw json.RawMessage) json.RawMessage {
	if !strings.Contains(string(raw), "{{") {
		return raw
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return raw
	}
	b, err := json.Marshal(f.walk(v))
	if err != nil {
		return raw
	}
	return b
}

func (f *filler) walk(v any) any {
	switch x := v.(type) {
	case string:
		return f.text(x)
	case []any:
		for i := range x {
			x[i] = f.walk(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = f.walk(x[k])
		}
	}
	return v
}

// Leftover says what went wrong with the clients after the last live step,
// if anything did: no check looked at it, so that step has to answer for it.
func (l *Live) Leftover(mask *run.Masker) string {
	text := problemText(l.session.TakeProblems(), nil, "")
	if text == "" {
		return ""
	}
	return "after this step, " + mask.Text(text)
}

// planSecrets hides what a plan writes out under a secret name, in a
// message's fields and an address's query. {{vars}} stay, since they show
// where a value comes from and not the value.
func planSecrets(a plan.LiveAction) plan.LiveAction {
	if head, query, ok := strings.Cut(a.URL, "?"); ok {
		ps := strings.Split(query, "&")
		for i, p := range ps {
			if k, v, ok := strings.Cut(p, "="); ok && run.SecretName(k) && !strings.Contains(v, "{{") {
				ps[i] = k + "=" + run.Masked
			}
		}
		a.URL = head + "?" + strings.Join(ps, "&")
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(a.Payload)))
	dec.UseNumber()
	if len(a.Payload) == 0 || dec.Decode(&v) != nil {
		return a
	}
	if hidden, changed := hideNamed(v); changed {
		a.Payload, _ = json.Marshal(hidden)
	}
	return a
}

func hideNamed(v any) (any, bool) {
	changed := false
	switch x := v.(type) {
	case []any:
		for i := range x {
			w, c := hideNamed(x[i])
			x[i], changed = w, changed || c
		}
	case map[string]any:
		for k, f := range x {
			if s := Text(f); run.SecretName(k) && f != nil && !strings.Contains(s, "{{") {
				x[k], changed = run.Masked, true
				continue
			}
			w, c := hideNamed(f)
			x[k], changed = w, changed || c
		}
	}
	return v, changed
}

// PlanSecrets says whether a live action has a secret written in it, under
// a name that looks like one, rather than in a var.
func PlanSecrets(a plan.LiveAction) bool {
	b := planSecrets(a)
	return b.URL != a.URL || string(b.Payload) != string(a.Payload)
}

// tooMany is a live or speed step's error once the session is full.
var tooMany = fmt.Sprintf("the clients heard more than %d messages in this scenario, which is more than a live step keeps", live.MaxRecords)

// HidePlan is a live or speed step without the secrets written in it, for a
// page that shows the plan: what is named like a secret and isn't a {{var}}.
func HidePlan(st plan.Step) plan.Step {
	pairs := func(ps []plan.Pair) []plan.Pair {
		out := slices.Clone(ps)
		for i, p := range out {
			if run.SecretName(p.Name) && !strings.Contains(p.Value, "{{") {
				out[i].Value = run.Masked
			}
		}
		return out
	}
	if st.Live != nil {
		l := *st.Live
		l.Actions = slices.Clone(l.Actions)
		for i, a := range l.Actions {
			a = planSecrets(a)
			a.Headers, a.Query = pairs(a.Headers), pairs(a.Query)
			l.Actions[i] = a
		}
		st.Live = &l
	}
	if st.Speed != nil {
		s := *st.Speed
		if s.Request != nil {
			r := *s.Request
			r.URL, r.Headers, r.Query = planSecrets(plan.LiveAction{URL: r.URL}).URL, pairs(r.Headers), pairs(r.Query)
			if r.Body != nil {
				b := *r.Body
				b.JSON = planSecrets(plan.LiveAction{Payload: b.JSON}).Payload
				r.Body = &b
			}
			s.Request = &r
		}
		if s.Command != nil {
			c := *s.Command
			c.Env = pairs(c.Env)
			s.Command = &c
		}
		if s.Start != nil {
			c := *s.Start
			c.Env = pairs(c.Env)
			s.Start = &c
		}
		if s.Message != nil {
			m := *s.Message
			m.Payload = planSecrets(plan.LiveAction{Payload: m.Payload}).Payload
			s.Message = &m
		}
		st.Speed = &s
	}
	return st
}

// DescribeLive says what a live step does, one line an action.
func DescribeLive(l plan.Live) []string {
	var out []string
	for _, a := range l.Actions {
		a = planSecrets(a)
		body := string(a.Payload)
		if a.Text != "" {
			body = a.Text
		}
		if body != "" {
			body = " " + strings.Join(strings.Fields(body), " ")
		}
		switch a.Do {
		case plan.DoOpen:
			s := a.Client + " connects to " + a.URL
			if a.Protocol != "" {
				s += " (" + a.Protocol + ")"
			}
			out = append(out, s)
		case plan.DoJoin:
			out = append(out, a.Client+" joins "+a.Topic+body)
		case plan.DoLeave:
			out = append(out, a.Client+" leaves "+a.Topic)
		case plan.DoSend:
			s := a.Client + " sends"
			if a.Event != "" {
				s += " " + a.Event + " to " + a.Topic
			} else if a.Topic != "" {
				s += " on " + a.Topic
			}
			out = append(out, s+body)
		case plan.DoPlay:
			ms := a.Ms
			if ms == 0 {
				ms = plan.DefaultToneMs
			}
			out = append(out, fmt.Sprintf("%s plays a %d Hz tone for %s", a.Client, a.Tone, time.Duration(ms)*time.Millisecond))
		case plan.DoClose:
			out = append(out, a.Client+" closes the connection")
		case plan.DoDrop:
			out = append(out, a.Client+" loses the connection")
		}
	}
	if l.ListenMs > 0 {
		out = append(out, fmt.Sprintf("everyone listens for %s", time.Duration(l.ListenMs)*time.Millisecond))
	}
	return out
}

// LiveLine is a live step on one line, for a step's summary.
func LiveLine(l plan.Live) string {
	lines := DescribeLive(l)
	switch len(lines) {
	case 0:
		return "check what arrived"
	case 1:
		return lines[0]
	}
	return fmt.Sprintf("%s, and %d more", lines[0], len(lines)-1)
}

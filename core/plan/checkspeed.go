package plan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Limits on a speed step. Heavy load is another tool's job.
const (
	maxSamples     = 1000 // in one round
	maxRounds      = 9
	maxConcurrency = 50
	maxMessages    = 1000 // in one step: a scenario keeps every message
)

// checkSpeed checks a speed step: it measures one thing, its checks are
// limits, and it takes enough samples for them. Any other step's checks
// can't use a speed step's subjects.
func checkSpeed(path string, st Step, clients map[string]*liveClient, setup bool, add func(path, msg, fix string)) {
	if st.Kind != KindSpeed || st.Speed == nil {
		for i, e := range st.Expect {
			if slices.Contains(SpeedSubjects, e.Subject) {
				add(fmt.Sprintf("%s.expect[%d]", path, i), fmt.Sprintf("%s is measured only by a speed step", e.Subject), "check it in a speed step, or check duration for one request")
			}
		}
		return
	}
	s := st.Speed.Defaults()
	what := 0
	for _, set := range []bool{s.Request != nil, s.Command != nil, s.Start != nil, s.Message != nil} {
		if set {
			what++
		}
	}
	if what != 1 {
		add(path+".speed", fmt.Sprintf("measures %d things, and a step measures one", what), "set one of request, command, start and message, and use a step for each")
	}
	for _, r := range []struct {
		name      string
		n, lo, hi int
	}{{"samples", s.Samples, 1, maxSamples}, {"rounds", s.Rounds, 1, maxRounds}, {"warmup", s.Warmup, 0, maxSamples}, {"concurrency", s.Concurrency, 1, maxConcurrency}, {"timeout_ms", s.TimeoutMs, 1, liveWaits}} {
		if r.n < r.lo || r.n > r.hi {
			add(path+".speed."+r.name, fmt.Sprintf("must be between %d and %d", r.lo, r.hi), "a speed step checks a limit; for heavy load, use a load testing tool")
		}
	}
	if s.Rounds%2 == 0 {
		add(path+".speed.rounds", "is even, so there is no middle round to judge", "use 3 or 5 rounds")
	}
	if s.Concurrency > 1 && (s.Start != nil || s.Message != nil) {
		add(path+".speed.concurrency", "works only with request and command", "remove it")
	}
	if s.Command != nil && s.Command.Command == "" || s.Start != nil && s.Start.Command == "" {
		add(path+".speed", "names no command to run", "give the command and its args")
	}
	if s.Request != nil && (s.Request.Method == "" || s.Request.URL == "") {
		add(path+".speed.request", "needs a method and a url", "give both")
	}
	if s.Start != nil && (s.Start.ReadyURL == "") == (s.Start.ReadyOutput == "") {
		add(path+".speed.start", "needs one sign that the program is ready", "set ready_url, or ready_output to some text it prints")
	}
	if m := s.Message; m != nil {
		checkLiveAction(path+".speed.message", m.Action(), clients, setup, add)
		if len(m.To) == 0 || len(m.Match) == 0 {
			add(path+".speed.message", "doesn't say who must hear it, or how to tell", `set to, such as ["ben"], and match, the fields of the row that arrives`)
		}
		for _, to := range m.To {
			if c := clients[to]; (c == nil || !c.open && !c.unknown) && !setup {
				add(path+".speed.message.to", fmt.Sprintf("%q isn't connected here", to), "open it in a live step above this one")
			}
		}
		if n := s.Samples*s.Rounds + s.Warmup; n > maxMessages {
			add(path+".speed.samples", fmt.Sprintf("makes %d messages, and a step sends at most %d", n, maxMessages), "take fewer samples or rounds")
		}
		if s.Samples*s.Rounds+s.Warmup > 1 && !strings.Contains(string(m.Payload)+m.Text, "{{sample}}") {
			add(path+".speed.message", "is the same every time, so a late one could pass for the next", "put {{sample}} in the message and in match")
		} else if b, _ := json.Marshal(m.Match); s.Samples*s.Rounds+s.Warmup > 1 && !strings.Contains(string(b), "{{sample}}") {
			add(path+".speed.message.match", "doesn't tell one sample from another", "put {{sample}} in match, as it is in the message")
		}
	}
	if len(st.Expect) == 0 {
		add(path+".expect", "is empty, so nothing would fail when it gets slow", `set a limit, such as {"subject": "p95", "op": "at_most", "value": 200}`)
	}
	for i, e := range st.Expect {
		ep := fmt.Sprintf("%s.expect[%d]", path, i)
		var n float64
		switch {
		case !slices.Contains(SpeedSubjects, e.Subject):
			add(ep+".subject", fmt.Sprintf("a speed step has no %s to check", e.Subject), "use "+strings.Join(SpeedSubjects, ", "))
		case !slices.Contains(SpeedOps, e.Op) || e.Not:
			add(ep+".op", "is not a limit", "use at_most, less_than, at_least or greater_than")
		case json.Unmarshal(e.Value, &n) != nil:
			add(ep+".value", "must be a number", "give the limit, in milliseconds for a time")
		case e.Subject == "error_rate" && (n < 0 || n > 1):
			add(ep+".value", "must be from 0 to 1", "0.01 is one in a hundred")
		case s.Samples < SamplesFor[e.Subject]:
			add(ep+".subject", fmt.Sprintf("needs %d samples in a round to mean anything, and the step takes %d", SamplesFor[e.Subject], s.Samples), "take more samples, or check p50 or max")
		}
	}
	if len(st.Capture) > 0 {
		add(path+".capture", "a speed step has nothing to hand on", "remove it")
	}
	if st.Retry != nil {
		add(path+".retry", "would try until a lucky run passes", "remove it; the step already judges its middle round")
	}
}

package plan

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// liveClient is what the plan has done with a client so far, so a step
// that uses one that isn't connected is caught before anything runs.
type liveClient struct {
	open     bool
	unknown  bool // a setup block may have opened it
	protocol string
}

// liveName is what a client may be called: a short name the page can head
// a lane with.
var liveName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.-]{0,39}$`)

// liveWaits caps listen_ms and timeout_ms, so a plan can't hang a run.
const liveWaits = 10 * 60 * 1000

// checkLive checks a live step: each action has the fields it needs and no
// others, clients are opened before they are used, and a check that
// something did not arrive listens first.
func checkLive(path string, st Step, clients map[string]*liveClient, setup bool, add func(path, msg, fix string)) {
	l := st.Live
	if len(l.Actions) == 0 && len(st.Expect) == 0 && l.ListenMs == 0 {
		add(path+".live", "has no actions, and the step has no checks", "open a client, send something, listen, or check what arrived")
	}
	for i, a := range l.Actions {
		checkLiveAction(fmt.Sprintf("%s.live.actions[%d]", path, i), a, clients, setup, add)
	}
	for _, w := range []struct {
		name string
		ms   int
	}{{"listen_ms", l.ListenMs}, {"timeout_ms", l.TimeoutMs}} {
		if w.ms < 0 || w.ms > liveWaits {
			add(path+".live."+w.name, fmt.Sprintf("must be between 0 and %d", liveWaits), "wait a few seconds, such as 5000")
		}
	}
	if st.Retry != nil {
		add(path+".retry", "would send the step's messages again on every try", "set live.timeout_ms: the checks wait that long to pass")
	}
	if l.ListenMs == 0 {
		for i, e := range st.Expect {
			if provesNothingCame(e) {
				add(fmt.Sprintf("%s.expect[%d]", path, i), "would pass before a late message could arrive",
					"set live.listen_ms, such as 500, so the step listens before it checks")
				break
			}
		}
	}
	for _, e := range st.Expect {
		if !rowSubject(e.Subject) {
			add(path+".expect", fmt.Sprintf("a live step has no %s to check", e.Subject), "check rows, row_count, row or column")
			break
		}
	}
}

// provesNothingCame says whether a check passes when no message arrives.
func provesNothingCame(e Expect) bool {
	if e.Not {
		return true
	}
	switch e.Op {
	case "absent", "is_empty":
		return true
	case "less_than", "at_most":
		return e.Subject == "row_count"
	case "count", "equals", "at_least":
		var n float64
		return json.Unmarshal(e.Value, &n) == nil && n <= 0 && (e.Op == "count" || e.Subject == "row_count")
	}
	return false
}

func checkLiveAction(path string, a LiveAction, clients map[string]*liveClient, setup bool, add func(path, msg, fix string)) {
	if !liveName.MatchString(a.Client) {
		add(path+".client", "is not a name a client can have", "name the client in up to 40 letters, digits, spaces, _, . or -, such as ana")
		return
	}
	need := map[string]bool{}
	c := clients[a.Client]
	if c == nil {
		c = &liveClient{unknown: setup}
		clients[a.Client] = c
	}
	if a.Do != DoOpen && !c.open && !c.unknown {
		switch a.Do {
		case DoJoin, DoLeave, DoSend, DoPlay, DoClose, DoDrop:
			add(path+".client", fmt.Sprintf("%q isn't connected here", a.Client), "open it first, in this step or an earlier one of this scenario")
		}
	}
	phoenix, call := c.protocol == ProtocolPhoenix, c.protocol == ProtocolLiveKit
	if !c.open && c.unknown {
		// The plan can't say here which protocol a block opened it with.
		// It is checked again with the block's steps in place.
		call = a.Do == DoPlay || a.Do == DoSend && a.Topic != "" && a.Event == ""
		phoenix = !call && (a.Topic != "" || a.Event != "")
	}
	switch a.Do {
	case DoOpen:
		need["url"], need["protocol"], need["headers"], need["query"] = true, true, true, true
		if c.open {
			add(path+".do", fmt.Sprintf("opens %q, which is already connected", a.Client), "close or drop it first, or use another client name")
		}
		if a.URL == "" {
			add(path+".url", "is empty", "give the address, such as {{base_url}}/socket; http and https work as ws and wss")
		}
		if a.Protocol != "" && a.Protocol != ProtocolPhoenix && a.Protocol != ProtocolLiveKit {
			add(path+".protocol", fmt.Sprintf("%q is not a protocol a live client speaks", a.Protocol), "use phoenix or livekit, or leave it out for plain messages")
		}
		if a.Protocol == ProtocolLiveKit {
			need["headers"] = false
			has := map[string]bool{}
			for _, q := range a.Query {
				has[q.Name] = true
			}
			if !has["token"] && !(has["room"] && has["api_key"] && has["api_secret"]) {
				add(path+".query", "doesn't say how to join the call", "give token, one your server made, or room, api_key and api_secret")
			}
		}
		c.open, c.unknown, c.protocol = true, false, a.Protocol
	case DoJoin, DoLeave:
		need["topic"], need["payload"] = true, a.Do == DoJoin
		if c.open && !phoenix {
			add(path+".do", fmt.Sprintf("%ss a topic, which only a phoenix client does", a.Do), "open the client with protocol phoenix, or send the message your server expects")
		}
		if a.Topic == "" {
			add(path+".topic", "is empty", "name the topic, such as room:lobby")
		}
	case DoSend:
		need["payload"], need["text"] = true, !phoenix
		need["topic"], need["event"] = phoenix || call, phoenix
		if phoenix && (a.Topic == "" || a.Event == "") {
			add(path, "a phoenix send needs topic and event", "name both, such as room:lobby and new_msg")
		}
		if !phoenix && (len(a.Payload) == 0) == (a.Text == "") {
			add(path, "needs payload or text, one of them", "give payload for JSON, or text for plain text")
		}
	case DoPlay:
		need["tone"], need["ms"] = true, true
		if c.open && !call {
			add(path+".do", "plays a tone, which only a livekit client does", "open the client with protocol livekit")
		}
		if a.Tone < 200 || a.Tone > 4000 || a.Tone%10 != 0 {
			add(path+".tone", "must be from 200 to 4000 Hz, in tens", "use 440 for one caller and 1000 for another, so each is told apart")
		}
		if a.Ms != 0 && (a.Ms < 500 || a.Ms > 60_000) {
			add(path+".ms", "must be between 500 and 60000", "a second is enough to be heard")
		}
	case DoClose, DoDrop:
		if a.Do == DoDrop && call {
			add(path+".do", "cuts a call, which a livekit client can't", "close it")
		}
		c.open, c.unknown = false, false
	default:
		add(path+".do", fmt.Sprintf("%q is not something a live step does", a.Do), "use open, join, send, play, leave, close or drop")
		return
	}
	if len(a.Payload) > 0 && !json.Valid(a.Payload) {
		add(path+".payload", "is not JSON", "give a JSON value")
	}
	for _, f := range []struct {
		name string
		set  bool
	}{{"url", a.URL != ""}, {"protocol", a.Protocol != ""}, {"headers", len(a.Headers) > 0}, {"query", len(a.Query) > 0}, {"topic", a.Topic != ""}, {"event", a.Event != ""}, {"payload", len(a.Payload) > 0}, {"text", a.Text != ""}, {"tone", a.Tone != 0}, {"ms", a.Ms != 0}} {
		if f.set && !need[f.name] {
			add(path+"."+f.name, fmt.Sprintf("is set, but %s doesn't use it", a.Do), "remove it")
		}
	}
}

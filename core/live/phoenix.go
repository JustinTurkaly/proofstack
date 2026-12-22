package live

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coder/websocket"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// Phoenix channels, version 2 of the JSON messages: each message is a list
// of the join's ref, the message's ref, the topic, the event and the
// payload. The server answers a push with phx_reply, which carries the
// push's ref.
const (
	phxJoin  = "phx_join"
	phxLeave = "phx_leave"
	phxReply = "phx_reply"
	phxError = "phx_error"
)

// ChannelCrashed is the event of the problem a crashed channel gives.
const ChannelCrashed = phxError

// push sends one message. answered, when set, is closed once the server's
// reply is kept.
func (s *Session) push(ctx context.Context, c *client, join, topic, event string, payload json.RawMessage, answered chan struct{}) error {
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	s.mu.Lock()
	ref := nextRef(c)
	if event == phxJoin {
		join = ref
	}
	c.pending[ref] = &pendingPush{event: event, answered: answered}
	switch event {
	case phxJoin:
		c.joins[topic] = ref
	case phxLeave:
		c.leaving[topic] = true
	}
	s.add(c, Record{Dir: Out, Topic: topic, Event: event, Payload: decode(payload)})
	s.mu.Unlock()
	b, err := json.Marshal([]any{join, ref, topic, event, json.RawMessage(compact(payload))})
	if err != nil {
		return fmt.Errorf("%s could not send: %v", c.name, err)
	}
	return s.write(ctx, c, b)
}

// ask pushes a message and waits until the answer is kept, or the
// connection ends, which the reader reports.
func (s *Session) ask(ctx context.Context, c *client, join, topic, event string, payload json.RawMessage, timeout time.Duration) error {
	answered := make(chan struct{})
	if err := s.push(ctx, c, join, topic, event, payload, answered); err != nil {
		return err
	}
	select {
	case <-answered:
		return nil
	case <-c.done:
		return nil
	case <-ctx.Done():
		what := "join"
		if event == phxLeave {
			what = "leave"
		}
		return fmt.Errorf("the server didn't answer %s's %s of %s within %s", c.name, what, topic, timeout)
	}
}

func (s *Session) join(ctx context.Context, c *client, a plan.LiveAction, timeout time.Duration) error {
	s.mu.Lock()
	already := c.joins[a.Topic] != ""
	s.mu.Unlock()
	if already {
		return fmt.Errorf("%s can't join %s: it already has", c.name, a.Topic)
	}
	// phoenix records the answer, in its place among the messages.
	err := s.ask(ctx, c, "", a.Topic, phxJoin, a.Payload, timeout)
	if err != nil {
		s.mu.Lock()
		delete(c.joins, a.Topic)
		s.mu.Unlock()
	}
	return err
}

func (s *Session) leave(ctx context.Context, c *client, a plan.LiveAction, timeout time.Duration) error {
	s.mu.Lock()
	join := c.joins[a.Topic]
	s.mu.Unlock()
	if join == "" {
		return fmt.Errorf("%s can't leave %s: it hasn't joined that topic", c.name, a.Topic)
	}
	return s.ask(ctx, c, join, a.Topic, phxLeave, nil, timeout)
}

// phoenix keeps one message from a Phoenix server. The answers to a join
// and a leave become state records, so a check reads "joined" and not the
// protocol's own words. The caller holds s.mu.
func (s *Session) phoenix(c *client, b []byte) {
	msg, ok := decode(b).([]any)
	if !ok || len(msg) != 5 {
		s.add(c, Record{Dir: In, Payload: decode(b)})
		return
	}
	str := func(i int) string { v, _ := msg[i].(string); return v }
	join, ref, topic, event, payload := str(0), str(1), str(2), str(3), msg[4]
	r := Record{Dir: In, Topic: topic, Event: event, Payload: payload}
	switch event {
	case phxReply:
		p := c.pending[ref]
		delete(c.pending, ref)
		if p == nil {
			break
		}
		r.ReplyTo = p.event
		m, _ := payload.(map[string]any)
		status, _ := m["status"].(string)
		problem := ""
		if topic == "phoenix" {
			return // a heartbeat's answer
		}
		switch p.event {
		case phxJoin:
			r = Record{Dir: State, Topic: topic, Event: Joined, Payload: m["response"]}
			if status != "ok" {
				r.Event = JoinRefused
				delete(c.joins, topic)
				problem = fmt.Sprintf("the server refused %s's join of %s: %s", c.name, topic, inline(m["response"]))
			}
		case phxLeave:
			r = Record{Dir: State, Topic: topic, Event: Left}
			delete(c.joins, topic)
			delete(c.leaving, topic)
		}
		if problem != "" {
			s.problem(c, r, problem)
		} else {
			s.add(c, r)
		}
		if p.answered != nil {
			close(p.answered)
		}
		return
	case phxError:
		if c.joins[topic] == join && join != "" {
			delete(c.joins, topic)
		}
		s.problem(c, r, fmt.Sprintf("%s's channel %s crashed on the server", c.name, topic))
		return
	case "phx_close":
		// After a leave this only repeats it. Otherwise the server ended the
		// channel on its own, which is worth keeping.
		if c.joins[topic] == "" || c.leaving[topic] {
			return
		}
		if c.joins[topic] == join {
			delete(c.joins, topic)
		}
	}
	s.add(c, r)
}

// beat keeps a Phoenix connection alive. Heartbeats aren't recorded.
func (s *Session) beat(ctx context.Context, c *client) {
	t := time.NewTicker(s.beatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.mu.Lock()
		ref := nextRef(c)
		c.pending[ref] = &pendingPush{event: "heartbeat"}
		s.mu.Unlock()
		b, _ := json.Marshal([]any{nil, ref, "phoenix", "heartbeat", map[string]any{}})
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := c.ws.Write(wctx, websocket.MessageText, b)
		cancel()
		if err != nil {
			return // the reader says how the connection ended
		}
	}
}

func inline(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

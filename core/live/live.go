// Package live drives WebSocket clients for live steps. A Session holds a
// scenario's named clients: it opens them, joins and leaves Phoenix topics,
// sends messages, and keeps every message each client sent or received as a
// Record, in the order they happened.
package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// Directions of a record.
const (
	In    = "in"    // the client received it
	Out   = "out"   // the client sent it
	State = "state" // something happened to the connection
)

// State records' events.
const (
	Opened      = "opened"
	Refused     = "refused" // the server answered the open with something else
	Joined      = "joined"
	JoinRefused = "join_refused"
	Left        = "left"
	Closed      = "closed"  // the server, or a close action, ended it
	Dropped     = "dropped" // a drop action, or a connection lost with no goodbye
)

// Limits on what a session keeps.
const (
	MaxMessage = 4 << 20 // one message's size
	MaxRecords = 10_000  // messages in one scenario
)

// heartbeatEvery is how often a Phoenix client says it's still there. The
// server closes a client that is silent for 60 seconds.
const heartbeatEvery = 25 * time.Second

// Record is one message, or one change to a connection.
type Record struct {
	N       int           // from 0, in the order they happened
	At      time.Duration // since the session began
	Client  string
	Conn    int // 1 for the client's first connection
	Dir     string
	Topic   string
	Event   string
	ReplyTo string // for a Phoenix answer: the event it answers
	Payload any    // decoded JSON, or a string
}

// Fields are the record as the step's checks see it.
func (r Record) Fields() map[string]any {
	f := map[string]any{"client": r.Client, "conn": r.Conn, "dir": r.Dir}
	for k, v := range map[string]string{"topic": r.Topic, "event": r.Event, "reply_to": r.ReplyTo} {
		if v != "" {
			f[k] = v
		}
	}
	if r.Payload != nil {
		f["payload"] = r.Payload
	}
	return f
}

// Problem is something that went wrong with a client and that no action
// asked for: the server refused it, closed it, or crashed its channel.
// Record is the one that says so, so a check about it can be told apart
// from a check about another client, topic or reason.
type Problem struct {
	Record Record
	Text   string
}

// Session is one scenario's clients and their messages.
type Session struct {
	mu        sync.Mutex
	start     time.Time
	records   []Record
	problems  []Problem
	clients   map[string]*client
	overflow  bool
	changed   chan struct{} // closed, and replaced, at each new record
	beatEvery time.Duration
	drivers   map[string]*driver // by protocol; only actions, which take turns, use it
}

// New starts a session with no clients.
func New() *Session {
	return &Session{start: time.Now(), clients: map[string]*client{}, drivers: map[string]*driver{}, beatEvery: heartbeatEvery, changed: make(chan struct{})}
}

type client struct {
	name    string
	conn    int
	phoenix bool
	ws      *websocket.Conn
	cancel  context.CancelFunc
	done    chan struct{} // closed when the reader stops
	ending  bool          // an action is ending the connection
	over    bool          // the connection has ended

	drv     *driver // set when a driver holds the connection, not ws
	opening bool    // the driver hasn't answered the open
	early   []Line  // what it heard before that

	ref     int
	joins   map[string]string       // topic to the join's ref
	leaving map[string]bool         // topics a leave is under way for
	pending map[string]*pendingPush // ref to the push waiting for its answer
}

type pendingPush struct {
	event    string
	answered chan struct{} // set when an action waits for the answer
}

// Records are the session's records so far.
func (s *Session) Records() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.records[:len(s.records):len(s.records)]
}

// Overflowed says the session stopped keeping messages at MaxRecords.
func (s *Session) Overflowed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.overflow
}

// InCall is the clients that are, or were, in a call.
func (s *Session) InCall() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for name, c := range s.clients {
		if c.drv != nil && c.drv.name == DriverPrefix+plan.ProtocolLiveKit {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Now is the time on the clock that records' At is read from.
func (s *Session) Now() time.Duration { return time.Since(s.start) }

// Await gives the first record from number from on that is the one wanted,
// waiting for it until ctx ends or the session stops keeping messages.
func (s *Session) Await(ctx context.Context, from int, wanted func(Record) bool) (Record, bool) {
	for {
		s.mu.Lock()
		recs, changed, full := s.records[from:len(s.records):len(s.records)], s.changed, s.overflow
		s.mu.Unlock()
		for _, r := range recs {
			if wanted(r) {
				return r, true
			}
		}
		if full {
			return Record{}, false
		}
		from += len(recs)
		select {
		case <-changed:
		case <-ctx.Done():
			return Record{}, false
		}
	}
}

// TakeProblems gives the problems seen since it was last called.
func (s *Session) TakeProblems() []Problem {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.problems
	s.problems = nil
	return p
}

// add keeps one record. The caller holds s.mu.
func (s *Session) add(c *client, r Record) {
	if len(s.records) >= MaxRecords {
		if !s.overflow {
			s.overflow = true
			close(s.changed) // no more records, so no one should wait for one
			s.changed = make(chan struct{})
		}
		return
	}
	r.N, r.At, r.Client, r.Conn = len(s.records), time.Since(s.start), c.name, c.conn
	s.records = append(s.records, r)
	close(s.changed)
	s.changed = make(chan struct{})
}

// problem keeps a record of something that went wrong. The caller holds
// s.mu.
func (s *Session) problem(c *client, r Record, text string) {
	s.add(c, r)
	r.Client, r.Conn = c.name, c.conn
	s.problems = append(s.problems, Problem{r, text})
}

// Do runs one action, whose {{vars}} are already filled in, and waits for
// the server's answer where there is one. An error means the action could
// not be done at all; a server that said no is a Problem.
func (s *Session) Do(ctx context.Context, a plan.LiveAction, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if a.Do == plan.DoOpen {
		return s.open(ctx, a, timeout)
	}
	s.mu.Lock()
	c := s.clients[a.Client]
	gone := c == nil || c.over
	s.mu.Unlock()
	if gone {
		return fmt.Errorf("%s can't %s: it isn't connected", a.Client, a.Do)
	}
	switch a.Do {
	case plan.DoJoin:
		return s.join(ctx, c, a, timeout)
	case plan.DoLeave:
		return s.leave(ctx, c, a, timeout)
	case plan.DoSend, plan.DoPlay:
		if c.drv != nil {
			return s.sendDriven(ctx, c, a)
		}
		return s.send(ctx, c, a)
	case plan.DoClose, plan.DoDrop:
		s.end(ctx, c, a.Do == plan.DoDrop)
		return nil
	}
	return fmt.Errorf("%q is not something a live step does", a.Do)
}

func (s *Session) open(ctx context.Context, a plan.LiveAction, timeout time.Duration) error {
	s.mu.Lock()
	c := &client{name: a.Client, conn: 1, phoenix: a.Protocol == plan.ProtocolPhoenix,
		done: make(chan struct{}), joins: map[string]string{}, leaving: map[string]bool{}, pending: map[string]*pendingPush{}}
	if old := s.clients[a.Client]; old != nil {
		if !old.over {
			s.mu.Unlock()
			return fmt.Errorf("%s can't open: it is already connected", a.Client)
		}
		c.conn = old.conn + 1
	}
	c.over = true // until the server says yes
	s.clients[a.Client] = c
	s.mu.Unlock()
	if plan.Driven(a.Protocol) {
		return s.openDriven(ctx, c, a)
	}

	addr, err := address(a)
	if err != nil {
		return fmt.Errorf("%s can't open: %v", a.Client, err)
	}
	h := http.Header{}
	for _, p := range a.Headers {
		h.Add(p.Name, p.Value)
	}
	opts := &websocket.DialOptions{HTTPHeader: h}
	if host := h.Get("Host"); host != "" {
		opts.Host = host
	}
	ws, resp, err := websocket.Dial(ctx, addr, opts)
	if err != nil {
		// An answer other than 101 is the server saying no, which a step
		// may be there to check. Anything else never reached a server that
		// speaks WebSocket.
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			body := ""
			if resp.Body != nil {
				b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
				body = strings.TrimSpace(string(b))
			}
			p := map[string]any{"status": resp.StatusCode}
			text := fmt.Sprintf("the server refused %s's connection with %d", c.name, resp.StatusCode)
			if body != "" {
				p["body"] = decode([]byte(body))
				text += ": " + body
			}
			s.mu.Lock()
			s.problem(c, Record{Dir: State, Event: Refused, Payload: p}, text)
			s.mu.Unlock()
			return nil
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%s could not connect within %s", c.name, timeout)
		}
		// The error quotes the whole address, with any key in its query.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s could not connect: %v", c.name, err)
	}
	ws.SetReadLimit(MaxMessage)
	rctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	c.ws, c.cancel, c.over = ws, cancel, false
	s.add(c, Record{Dir: State, Event: Opened})
	s.mu.Unlock()
	go s.read(rctx, c)
	if c.phoenix {
		go s.beat(rctx, c)
	}
	return nil
}

// address is where an open connects: the URL with its query added, and for
// Phoenix the version of its messages.
func address(a plan.LiveAction) (string, error) {
	u, err := url.Parse(a.URL)
	if err != nil {
		return "", errors.New("the url doesn't parse") // it may hold a secret, so never quote it
	}
	switch u.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return "", errors.New("the url must start with ws, wss, http or https")
	}
	q := u.Query()
	for _, p := range a.Query {
		q.Add(p.Name, p.Value)
	}
	if a.Protocol == plan.ProtocolPhoenix && q.Get("vsn") == "" {
		q.Set("vsn", "2.0.0")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// read keeps a client's messages until its connection ends.
func (s *Session) read(ctx context.Context, c *client) {
	defer close(c.done)
	for {
		typ, b, err := c.ws.Read(ctx)
		if err != nil {
			s.ended(c, err)
			return
		}
		s.mu.Lock()
		switch {
		case typ == websocket.MessageBinary:
			s.add(c, Record{Dir: In, Payload: map[string]any{"binary_bytes": len(b)}})
		case c.phoenix:
			s.phoenix(c, b)
		default:
			s.add(c, Record{Dir: In, Payload: decode(b)})
		}
		s.mu.Unlock()
	}
}

// ended records how a connection ended, once.
func (s *Session) ended(c *client, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.over {
		return
	}
	c.over = true
	c.cancel()
	if c.ending {
		return // the action that ended it records it
	}
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		p := map[string]any{"by": "server", "code": int(ce.Code)}
		text := fmt.Sprintf("the server closed %s's connection with code %d", c.name, ce.Code)
		if ce.Reason != "" {
			p["reason"] = ce.Reason
			text += ": " + ce.Reason
		}
		s.problem(c, Record{Dir: State, Event: Closed, Payload: p}, text)
		return
	}
	s.problem(c, Record{Dir: State, Event: Dropped, Payload: map[string]any{"by": "server"}},
		fmt.Sprintf("%s's connection was lost: %v", c.name, err))
}

// end closes a client's connection, politely or by cutting it.
func (s *Session) end(ctx context.Context, c *client, drop bool) {
	s.mu.Lock()
	if c.over {
		s.mu.Unlock()
		return
	}
	c.ending = true
	r := Record{Dir: State, Event: Closed, Payload: map[string]any{"by": "client"}}
	if drop {
		r.Event = Dropped
	}
	s.add(c, r)
	s.mu.Unlock()
	if c.drv != nil {
		_, _ = c.drv.ask(ctx, Request{Do: plan.DoClose, Client: c.name})
		s.mu.Lock()
		c.over = true
		s.mu.Unlock()
		return
	}
	if drop {
		_ = c.ws.CloseNow()
	} else {
		// A server that won't say goodbye back is cut off when time is up.
		bye := make(chan struct{})
		go func() {
			defer close(bye)
			_ = c.ws.Close(websocket.StatusNormalClosure, "")
		}()
		select {
		case <-bye:
		case <-ctx.Done():
		}
	}
	c.cancel()
	<-c.done
	s.mu.Lock()
	c.over = true
	s.mu.Unlock()
}

// Close ends every client's connection. Nothing it does is recorded.
func (s *Session) Close() {
	s.mu.Lock()
	var open []*client
	for _, c := range s.clients {
		if !c.over {
			c.ending = true
			if c.drv == nil {
				open = append(open, c)
			}
		}
	}
	s.mu.Unlock()
	for _, c := range open {
		_ = c.ws.CloseNow()
		c.cancel()
		<-c.done
	}
	for _, d := range s.drivers {
		d.stop() // which ends its clients
	}
}

func (s *Session) send(ctx context.Context, c *client, a plan.LiveAction) error {
	if c.phoenix {
		s.mu.Lock()
		join := c.joins[a.Topic]
		s.mu.Unlock()
		if join == "" {
			return fmt.Errorf("%s can't send to %s: it hasn't joined that topic", c.name, a.Topic)
		}
		return s.push(ctx, c, join, a.Topic, a.Event, a.Payload, nil)
	}
	b := []byte(a.Text)
	if len(a.Payload) > 0 {
		b = compact(a.Payload)
	}
	s.mu.Lock()
	s.add(c, Record{Dir: Out, Payload: decode(b)})
	s.mu.Unlock()
	return s.write(ctx, c, b)
}

func (s *Session) write(ctx context.Context, c *client, b []byte) error {
	if err := c.ws.Write(ctx, websocket.MessageText, b); err != nil {
		return fmt.Errorf("%s could not send: %v", c.name, err)
	}
	return nil
}

// decode reads a message as JSON when it is JSON, and as text otherwise.
func decode(b []byte) any {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil || dec.More() {
		return string(b)
	}
	if _, err := dec.Token(); err != io.EOF {
		return string(b)
	}
	return v
}

func compact(raw json.RawMessage) []byte {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

func nextRef(c *client) string {
	c.ref++
	return strconv.Itoa(c.ref)
}

package live

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// A driver is a program that speaks a protocol for live clients, so what
// that protocol needs stays out of proofstack. It is found on PATH as
// DriverPrefix and the protocol's name, runs for as long as the scenario,
// and speaks one JSON document a line: requests on its stdin, and answers
// and events on its stdout. docs/live-drivers.md is the protocol.
const DriverPrefix = "prooflive-"

// driverVersion is the "driver" field of the first line a driver prints.
const driverVersion = "live-driver/v1"

// Request is one line proofstack writes to a driver.
type Request struct {
	ID     int               `json:"id"`
	Do     string            `json:"do"` // open, send, play or close
	Client string            `json:"client"`
	URL    string            `json:"url,omitempty"`
	Params map[string]string `json:"params,omitempty"` // an open's query
	Topic  string            `json:"topic,omitempty"`
	Text   string            `json:"text,omitempty"`
	JSON   json.RawMessage   `json:"json,omitempty"`
	Tone   int               `json:"tone,omitempty"` // in Hz
	Ms     int               `json:"ms,omitempty"`
}

// Line is one line a driver writes: its hello, the answer to a request (ID
// is set) or something a client heard (Event is).
type Line struct {
	Driver  string `json:"driver,omitempty"`
	ID      int    `json:"id,omitempty"`
	Error   string `json:"error,omitempty"`   // the request couldn't be done
	Refused any    `json:"refused,omitempty"` // the server said no to an open, and how

	Client  string `json:"client,omitempty"`
	Event   string `json:"event,omitempty"`
	Topic   string `json:"topic,omitempty"`
	Payload any    `json:"payload,omitempty"`
	Ended   string `json:"ended,omitempty"` // the client's connection is over, and why
}

type driver struct {
	name    string
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     io.Closer
	stderr  *lastBytes
	exited  chan struct{}
	writing sync.Mutex

	mu      sync.Mutex
	id      int
	waiting map[int]chan Line
	dead    string // why the driver is gone
}

// startDriver starts the program for a protocol and waits for its hello.
func startDriver(ctx context.Context, s *Session, protocol string) (*driver, error) {
	bin, err := exec.LookPath(DriverPrefix + protocol)
	if err != nil {
		return nil, fmt.Errorf("a %s client needs the program %s on PATH; docs/live-drivers.md says how to install it", protocol, DriverPrefix+protocol)
	}
	d := &driver{name: DriverPrefix + protocol, cmd: exec.Command(bin), stderr: &lastBytes{max: 4096}, exited: make(chan struct{}), waiting: map[int]chan Line{}}
	d.cmd.Stderr, d.cmd.WaitDelay = d.stderr, time.Second
	if d.in, err = d.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	out, err := d.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	d.out = out
	if err := d.cmd.Start(); err != nil {
		return nil, fmt.Errorf("%s: %v", d.name, err)
	}
	hello := make(chan Line, 1)
	go d.read(s, out, hello)
	select {
	case l, ok := <-hello:
		if !ok {
			return nil, errors.New(d.gone())
		}
		if l.Driver != driverVersion {
			d.stop()
			return nil, fmt.Errorf("%s speaks %q, and this proofstack speaks %q; install the version that goes with it", d.name, l.Driver, driverVersion)
		}
	case <-ctx.Done():
		d.stop()
		return nil, fmt.Errorf("%s didn't start in time", d.name)
	}
	return d, nil
}

func (d *driver) read(s *Session, out io.Reader, hello chan<- Line) {
	defer close(d.exited)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), MaxMessage)
	first := true
	bad := ""
	for sc.Scan() {
		var l Line
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.UseNumber()
		if err := dec.Decode(&l); err != nil {
			bad = d.name + " wrote a line that isn't JSON"
			break
		}
		if first {
			first = false
			hello <- l
			continue
		}
		if l.ID != 0 {
			d.mu.Lock()
			w := d.waiting[l.ID]
			delete(d.waiting, l.ID)
			d.mu.Unlock()
			if w != nil {
				w <- l
			}
			continue
		}
		s.heard(d, l)
	}
	if err := sc.Err(); err != nil && bad == "" {
		bad = fmt.Sprintf("%s: %v", d.name, err)
	}
	if bad != "" {
		d.kill()
	}
	err := d.cmd.Wait()
	if bad == "" {
		bad = d.name + " stopped"
		if err != nil {
			bad += ": " + err.Error()
		}
		if said := d.stderr.String(); said != "" {
			bad += ", saying: " + said
		}
	}
	d.mu.Lock()
	d.dead = bad
	for id, w := range d.waiting {
		delete(d.waiting, id)
		w <- Line{Error: bad}
	}
	d.mu.Unlock()
	close(hello)
	s.driverGone(d, bad)
}

func (d *driver) gone() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dead
}

// ask sends a request and waits for its answer.
func (d *driver) ask(ctx context.Context, r Request) (Line, error) {
	w, wrote := make(chan Line, 1), make(chan struct{})
	d.mu.Lock()
	if d.dead != "" {
		d.mu.Unlock()
		return Line{}, errors.New(d.dead)
	}
	d.id++
	r.ID = d.id
	d.waiting[r.ID] = w
	d.mu.Unlock()
	b, err := json.Marshal(r)
	if err != nil {
		return Line{}, err
	}
	go func() {
		d.writing.Lock()
		defer d.writing.Unlock()
		// An error means it stopped, and read says why.
		_, _ = d.in.Write(append(b, '\n'))
		close(wrote)
	}()
	select {
	case l := <-w:
		if l.Error != "" {
			return l, errors.New(l.Error)
		}
		return l, nil
	case <-ctx.Done():
		select {
		case <-wrote:
		default: // it reads nothing, so it will do nothing more
			d.kill()
		}
		return Line{}, fmt.Errorf("%s didn't answer in time", d.name)
	}
}

// kill ends the driver at once. Closing its output as well ends the read,
// even if something the driver started still holds the other side.
func (d *driver) kill() {
	_ = d.cmd.Process.Kill()
	_ = d.out.Close()
}

// stop has the driver end its clients and exit, and makes sure it does.
func (d *driver) stop() {
	_ = d.in.Close()
	select {
	case <-d.exited:
	case <-time.After(3 * time.Second):
		d.kill()
		<-d.exited
	}
}

// heard keeps something a driver says a client heard.
func (s *Session) heard(d *driver, l Line) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.clients[l.Client]
	if c == nil || c.drv != d || c.ending {
		return
	}
	if c.opening {
		c.early = append(c.early, l) // told before the open was answered
		return
	}
	s.keep(c, l)
}

// keep records a driver's line for a client. The caller holds s.mu.
func (s *Session) keep(c *client, l Line) {
	if c.over {
		return
	}
	if l.Ended != "" {
		c.over = true
		s.problem(c, Record{Dir: State, Event: Closed, Payload: map[string]any{"by": "server", "reason": l.Ended}},
			fmt.Sprintf("the server ended %s's connection: %s", c.name, l.Ended))
		return
	}
	s.add(c, Record{Dir: In, Topic: l.Topic, Event: l.Event, Payload: l.Payload})
}

// driverGone ends the clients of a driver that stopped.
func (s *Session) driverGone(d *driver, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.clients {
		if c.drv == d && !c.over && !c.ending {
			s.dropped(c, why)
		}
	}
}

func (s *Session) dropped(c *client, why string) {
	c.over = true
	s.problem(c, Record{Dir: State, Event: Dropped, Payload: map[string]any{"by": "driver"}},
		fmt.Sprintf("%s's connection was lost: %s", c.name, why))
}

// openDriven connects a client through its protocol's driver.
func (s *Session) openDriven(ctx context.Context, c *client, a plan.LiveAction) error {
	d := s.drivers[a.Protocol]
	if d == nil || d.gone() != "" {
		var err error
		if d, err = startDriver(ctx, s, a.Protocol); err != nil {
			return fmt.Errorf("%s could not connect: %v", c.name, err)
		}
		s.mu.Lock()
		s.drivers[a.Protocol] = d
		s.mu.Unlock()
	}
	params := map[string]string{}
	for _, p := range a.Query {
		params[p.Name] = p.Value
	}
	s.mu.Lock()
	c.drv, c.opening = d, true
	s.mu.Unlock()
	l, err := d.ask(ctx, Request{Do: plan.DoOpen, Client: c.name, URL: a.URL, Params: params})
	s.mu.Lock()
	defer s.mu.Unlock()
	early := c.early
	c.early, c.opening = nil, false
	if err != nil {
		return fmt.Errorf("%s could not connect: %v", c.name, err)
	}
	if l.Refused != nil {
		text := fmt.Sprintf("the server refused %s's connection", c.name)
		if m, ok := l.Refused.(map[string]any); ok && m["reason"] != nil {
			text += fmt.Sprintf(": %v", m["reason"])
		}
		s.problem(c, Record{Dir: State, Event: Refused, Payload: l.Refused}, text)
		return nil
	}
	c.over = false
	s.add(c, Record{Dir: State, Event: Opened})
	for _, l := range early {
		s.keep(c, l)
	}
	if why := d.gone(); why != "" && !c.over { // since it answered
		s.dropped(c, why)
	}
	return nil
}

func (s *Session) sendDriven(ctx context.Context, c *client, a plan.LiveAction) error {
	if a.Do == plan.DoPlay && a.Ms == 0 {
		a.Ms = plan.DefaultToneMs
	}
	r := Request{Do: a.Do, Client: c.name, Topic: a.Topic, Text: a.Text, Tone: a.Tone, Ms: a.Ms}
	rec := Record{Dir: Out, Topic: a.Topic, Payload: a.Text}
	if len(a.Payload) > 0 {
		r.JSON = compact(a.Payload)
		rec.Payload = decode(r.JSON)
	}
	if a.Do == plan.DoPlay {
		rec.Event, rec.Payload = "play", map[string]any{"tone": a.Tone, "ms": a.Ms}
	}
	s.mu.Lock()
	s.add(c, rec)
	s.mu.Unlock()
	if _, err := c.drv.ask(ctx, r); err != nil {
		return fmt.Errorf("%s could not %s: %v", c.name, a.Do, err)
	}
	return nil
}

// lastBytes keeps the end of what is written to it.
type lastBytes struct {
	mu  sync.Mutex
	max int
	b   []byte
}

func (l *lastBytes) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b = append(l.b, b...)
	if n := len(l.b) - l.max; n > 0 {
		l.b = l.b[n:]
	}
	return len(b), nil
}

func (l *lastBytes) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(string(l.b))
}

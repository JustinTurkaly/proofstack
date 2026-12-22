// A small chat server for the live-steps example. It speaks to clients two
// ways, over the same rooms: plain JSON at /ws, and Phoenix channels
// (version 2 messages) at /socket/websocket. An HTTP POST also puts a
// message in a room, so a plan can post one and check who heard it.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type message struct {
	ID   int    `json:"id"`
	From string `json:"from"`
	Text string `json:"text"`
}

// member is one client in one room. tell sends it an event.
type member struct {
	name string
	tell func(event string, payload any)
}

type hub struct {
	mu      sync.Mutex
	rooms   map[string]map[*member]bool
	history map[string][]message
	conns   map[string]map[*websocket.Conn]bool
	next    int
}

func (h *hub) join(room string, m *member) []message {
	h.mu.Lock()
	defer h.mu.Unlock()
	for o := range h.rooms[room] {
		o.tell("member_joined", map[string]string{"name": m.name})
	}
	if h.rooms[room] == nil {
		h.rooms[room] = map[*member]bool{}
	}
	h.rooms[room][m] = true
	return append([]message{}, h.history[room]...)
}

func (h *hub) leave(room string, m *member) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.rooms[room][m] {
		return
	}
	delete(h.rooms[room], m)
	for o := range h.rooms[room] {
		o.tell("member_left", map[string]string{"name": m.name})
	}
}

func (h *hub) post(room, from, text string) message {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	msg := message{h.next, from, text}
	h.history[room] = append(h.history[room], msg)
	for m := range h.rooms[room] {
		m.tell("message", msg)
	}
	return msg
}

// accept lets a client in when it gives a name and the right key.
func (h *hub) accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, string, func()) {
	name := r.URL.Query().Get("name")
	if r.URL.Query().Get("key") != "open-sesame-327" || name == "" {
		http.Error(w, `{"error":"wrong key"}`, http.StatusForbidden)
		return nil, "", nil
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil, "", nil
	}
	h.mu.Lock()
	if h.conns[name] == nil {
		h.conns[name] = map[*websocket.Conn]bool{}
	}
	h.conns[name][c] = true
	h.mu.Unlock()
	return c, name, func() {
		h.mu.Lock()
		delete(h.conns[name], c)
		h.mu.Unlock()
		_ = c.CloseNow()
	}
}

// sender writes a client's messages from one goroutine, in order.
func sender(ctx context.Context, c *websocket.Conn) func(any) {
	out := make(chan any, 256)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case v := <-out:
				b, _ := json.Marshal(v)
				if c.Write(ctx, websocket.MessageText, b) != nil {
					return
				}
			}
		}
	}()
	return func(v any) {
		select {
		case out <- v:
		default: // a client too slow to keep up misses messages
		}
	}
}

// plain speaks JSON objects: {"join": "tea"} and {"say": "hi"}.
func (h *hub) plain(w http.ResponseWriter, r *http.Request) {
	c, name, done := h.accept(w, r)
	if c == nil {
		return
	}
	defer done()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	send := sender(ctx, c)
	me := &member{name: name, tell: func(event string, p any) { send(map[string]any{"type": event, "data": p}) }}
	room := ""
	defer func() { h.leave(room, me) }()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var in struct{ Join, Say string }
		if json.Unmarshal(b, &in) != nil {
			send(map[string]any{"type": "error", "data": "not JSON"})
			continue
		}
		if in.Join != "" {
			h.leave(room, me)
			room = in.Join
			send(map[string]any{"type": "welcome", "data": map[string]any{"room": room, "history": h.join(room, me)}})
		}
		if in.Say != "" && room != "" {
			h.post(room, name, in.Say)
		}
	}
}

// phoenix speaks Phoenix channels: [join_ref, ref, topic, event, payload].
func (h *hub) phoenix(w http.ResponseWriter, r *http.Request) {
	c, name, done := h.accept(w, r)
	if c == nil {
		return
	}
	defer done()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	send := sender(ctx, c)
	type channel struct {
		me  *member
		ref any
	}
	in := map[string]channel{}
	defer func() {
		for t, ch := range in {
			h.leave(strings.TrimPrefix(t, "room:"), ch.me)
		}
	}()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m [5]any
		if json.Unmarshal(b, &m) != nil {
			return
		}
		topic, _ := m[2].(string)
		event, _ := m[3].(string)
		body, _ := m[4].(map[string]any)
		reply := func(status string, response any) {
			send([]any{m[0], m[1], topic, "phx_reply", map[string]any{"status": status, "response": response}})
		}
		room := strings.TrimPrefix(topic, "room:")
		switch ch, joined := in[topic]; {
		case event == "heartbeat":
			reply("ok", map[string]any{})
		case event == "phx_join" && room == "staff":
			reply("error", map[string]any{"reason": "staff only"})
		case event == "phx_join":
			ref := m[0]
			me := &member{name: name, tell: func(e string, p any) { send([]any{ref, nil, topic, e, p}) }}
			in[topic] = channel{me, ref}
			reply("ok", map[string]any{"history": h.join(room, me)})
		case !joined:
			reply("error", map[string]any{"reason": "unmatched topic"})
		case event == "phx_leave":
			h.leave(room, ch.me)
			delete(in, topic)
			reply("ok", map[string]any{})
			send([]any{ch.ref, ch.ref, topic, "phx_close", map[string]any{}})
		case event == "say":
			text, _ := body["text"].(string)
			reply("ok", map[string]any{"id": h.post(room, name, text).ID})
		case event == "crash":
			h.leave(room, ch.me)
			delete(in, topic)
			send([]any{ch.ref, ch.ref, topic, "phx_error", map[string]any{}})
		}
	}
}

func (h *hub) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", h.plain)
	mux.HandleFunc("GET /socket/websocket", h.phoenix)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("POST /rooms/{room}/messages", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ From, Text string }
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Text == "" {
			http.Error(w, `{"error":"text is missing"}`, http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(h.post(r.PathValue("room"), in.From, in.Text))
	})
	// Removing a member closes their connections with a reason.
	mux.HandleFunc("DELETE /members/{name}", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		var cs []*websocket.Conn
		for c := range h.conns[r.PathValue("name")] {
			cs = append(cs, c)
		}
		h.mu.Unlock()
		for _, c := range cs {
			go c.Close(websocket.StatusPolicyViolation, "removed from the chat")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8127", "address to listen on")
	flag.Parse()
	h := &hub{rooms: map[string]map[*member]bool{}, history: map[string][]message{}, conns: map[string]map[*websocket.Conn]bool{}}
	s := &http.Server{Addr: *addr, Handler: h.routes(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(s.ListenAndServe())
}

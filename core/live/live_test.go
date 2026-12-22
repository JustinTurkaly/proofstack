package live

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// serve runs a WebSocket server that hands each connection to f.
func serve(t *testing.T, f func(ctx context.Context, c *websocket.Conn)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		f(r.Context(), c)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func do(t *testing.T, s *Session, a plan.LiveAction) error {
	t.Helper()
	return s.Do(context.Background(), a, time.Second)
}

func waitFor(t *testing.T, s *Session, event string) Record {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		for _, r := range s.Records() {
			if r.Event == event {
				return r
			}
		}
	}
	t.Fatalf("no %s record in %+v", event, s.Records())
	return Record{}
}

func TestConnectionNeverMade(t *testing.T) {
	s := New()
	defer s.Close()
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: "http://127.0.0.1:1/ws"}); err == nil || !strings.Contains(err.Error(), "ana could not connect") {
		t.Errorf("got %v", err)
	}
	if err := do(t, s, plan.LiveAction{Do: "send", Client: "ana", Text: "x"}); err == nil || !strings.Contains(err.Error(), "isn't connected") {
		t.Errorf("got %v", err)
	}
	// A bad address may hold a key, so the error never quotes it.
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ben", URL: "ftp://x?key=hush"}); err == nil || strings.Contains(err.Error(), "hush") {
		t.Errorf("got %v", err)
	}
}

func TestServerGoneWithNoGoodbye(t *testing.T) {
	url := serve(t, func(_ context.Context, c *websocket.Conn) { _ = c.CloseNow() })
	s := New()
	defer s.Close()
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: url}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, Dropped)
	if p := s.TakeProblems(); len(p) != 1 || p[0].Record.Event != Dropped {
		t.Errorf("problems: %+v", p)
	}
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: url}); err != nil {
		t.Fatal(err)
	}
	if rs := s.Records(); rs[2].Conn != 2 {
		t.Errorf("the second connection is %d", rs[2].Conn)
	}
}

func TestPhoenixJoinNeverAnswered(t *testing.T) {
	url := serve(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			if _, _, err := c.Read(ctx); err != nil {
				return
			}
		}
	})
	s := New()
	defer s.Close()
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: url, Protocol: "phoenix"}); err != nil {
		t.Fatal(err)
	}
	err := s.Do(context.Background(), plan.LiveAction{Do: "join", Client: "ana", Topic: "room:a"}, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "didn't answer ana's join of room:a within 50ms") {
		t.Errorf("got %v", err)
	}
}

func TestPhoenixHeartbeats(t *testing.T) {
	beats := make(chan string, 100)
	url := serve(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			var m [5]any
			_ = json.Unmarshal(b, &m)
			select {
			case beats <- string(b):
			default:
			}
			r, _ := json.Marshal([]any{nil, m[1], "phoenix", "phx_reply", map[string]any{"status": "ok", "response": map[string]any{}}})
			_ = c.Write(ctx, websocket.MessageText, r)
		}
	})
	s := New()
	s.beatEvery = 10 * time.Millisecond
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: url, Protocol: "phoenix"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case b := <-beats:
			if !strings.Contains(b, `"phoenix","heartbeat"`) {
				t.Errorf("got %s", b)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no heartbeat")
		}
	}
	s.Close()
	if rs := s.Records(); len(rs) != 1 {
		t.Errorf("heartbeats should not be kept: %+v", rs)
	}
}

// A server that won't finish the closing handshake can't hold a step up.
func TestCloseKeepsToItsTime(t *testing.T) {
	url := serve(t, func(ctx context.Context, c *websocket.Conn) {
		for c.Write(ctx, websocket.MessageText, []byte(`"noise"`)) == nil {
			time.Sleep(time.Millisecond)
		}
	})
	s := New()
	defer s.Close()
	if err := do(t, s, plan.LiveAction{Do: "open", Client: "ana", URL: url}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := s.Do(context.Background(), plan.LiveAction{Do: "close", Client: "ana"}, 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("close took %s", took)
	}
}

// Only the protocol's own heartbeat is left out of the records.
func TestPhoenixEventNamedHeartbeat(t *testing.T) {
	url := serve(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			var m [5]any
			_ = json.Unmarshal(b, &m)
			r, _ := json.Marshal([]any{m[0], m[1], m[2], "phx_reply", map[string]any{"status": "ok", "response": map[string]any{}}})
			_ = c.Write(ctx, websocket.MessageText, r)
		}
	})
	s := New()
	defer s.Close()
	for _, a := range []plan.LiveAction{{Do: "open", Client: "ana", URL: url, Protocol: "phoenix"}, {Do: "join", Client: "ana", Topic: "t"}, {Do: "send", Client: "ana", Topic: "t", Event: "heartbeat"}} {
		if err := do(t, s, a); err != nil {
			t.Fatal(err)
		}
	}
	if r := waitFor(t, s, "phx_reply"); r.ReplyTo != "heartbeat" {
		t.Errorf("%+v", r)
	}
}

func TestDecode(t *testing.T) {
	if v := decode([]byte(`{"a":1} x`)); v != `{"a":1} x` {
		t.Errorf("trailing text: %v", v)
	}
	if v := decode([]byte("hello")); v != "hello" {
		t.Errorf("text: %v", v)
	}
	if m, _ := decode([]byte(`{"id":9007199254740993}`)).(map[string]any); m["id"] != json.Number("9007199254740993") {
		t.Errorf("big id: %v", m)
	}
}

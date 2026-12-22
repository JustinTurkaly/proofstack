package conformance

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Mock is the API the kitchen-sink plan runs against, one endpoint per
// scenario. Every path sits under /pass/ or /fail/: the same plan passes
// against the first and fails on purpose against the second.
func Mock() http.Handler {
	m := &mock{calls: map[string]int{}}
	mux := http.NewServeMux()
	for _, mode := range []string{"pass", "fail"} {
		fail := mode == "fail"
		p := "/" + mode
		mux.HandleFunc("GET "+p+"/text", func(w http.ResponseWriter, r *http.Request) { m.text(w, fail) })
		mux.HandleFunc("GET "+p+"/json", func(w http.ResponseWriter, r *http.Request) { m.json(w, fail) })
		mux.HandleFunc("GET "+p+"/types", func(w http.ResponseWriter, r *http.Request) { m.types(w, fail) })
		mux.HandleFunc(p+"/echo", func(w http.ResponseWriter, r *http.Request) { m.echo(w, r, fail) })
		mux.HandleFunc("GET "+p+"/token", func(w http.ResponseWriter, r *http.Request) { m.token(w, fail) })
		mux.HandleFunc("GET "+p+"/retry", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"ready": !fail && m.call(p+"/retry") >= 3})
		})
		mux.HandleFunc("GET "+p+"/job", func(w http.ResponseWriter, r *http.Request) {
			state := "pending"
			if !fail && m.call(p+"/job") >= 3 {
				state = "done"
			}
			writeJSON(w, map[string]any{"state": state})
		})
		mux.HandleFunc("GET "+p+"/page", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			label := "Save"
			if fail {
				label = "Cancel"
			}
			_, _ = io.WriteString(w, `<!doctype html><title>Kit</title><button onclick="document.title='Saved'">`+label+`</button>`)
		})
		// WireMock's request journal, for data steps: the pass side saw
		// the JSON endpoint, the fail side saw nothing.
		mux.HandleFunc("POST "+p+"/__admin/requests/find", func(w http.ResponseWriter, r *http.Request) {
			reqs := []any{}
			if !fail {
				reqs = append(reqs, map[string]any{"method": "GET", "url": p + "/json", "body": ""})
			}
			writeJSON(w, map[string]any{"requests": reqs})
		})
		// A page to time; the fail side takes 100 ms.
		mux.HandleFunc("GET "+p+"/speed", func(w http.ResponseWriter, _ *http.Request) {
			if fail {
				time.Sleep(100 * time.Millisecond)
			}
			writeJSON(w, map[string]any{"ok": true})
		})
		// A WebSocket that counts to two and answers what it's told; the fail
		// side counts backwards.
		mux.HandleFunc("GET "+p+"/ws", func(w http.ResponseWriter, r *http.Request) {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			counts := []string{`{"n":1}`, `{"n":2}`}
			if fail {
				counts[0], counts[1] = counts[1], counts[0]
			}
			for _, m := range counts {
				if c.Write(r.Context(), websocket.MessageText, []byte(m)) != nil {
					return
				}
			}
			for {
				_, b, err := c.Read(r.Context())
				if err != nil {
					return
				}
				_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"heard":`+string(b)+`}`))
			}
		})
		mux.HandleFunc("GET "+p+"/form", func(w http.ResponseWriter, r *http.Request) { m.form(w, fail) })
		// A session cookie: login sets it, me answers 200 only with it. In fail
		// mode login sets none, so me answers 401 (HONEY-230).
		mux.HandleFunc("GET "+p+"/login", func(w http.ResponseWriter, r *http.Request) {
			if !fail {
				http.SetCookie(w, &http.Cookie{Name: "ks_session", Value: "ok", Path: p, HttpOnly: true})
			}
			writeJSON(w, map[string]any{"signed_in": !fail})
		})
		mux.HandleFunc("GET "+p+"/me", func(w http.ResponseWriter, r *http.Request) {
			if c, err := r.Cookie("ks_session"); err != nil || c.Value != "ok" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"error":"unauthenticated"}`)
				return
			}
			writeJSON(w, map[string]any{"user": "ada"})
		})
	}
	return mux
}

type mock struct {
	mu    sync.Mutex
	calls map[string]int
}

// call counts calls to one endpoint and returns the count, this one included.
func (m *mock) call(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls[key]++
	return m.calls[key]
}

func (m *mock) text(w http.ResponseWriter, fail bool) {
	kit, body := "alpha-beta", "hello conformance"
	if fail {
		kit, body = "zeta", "goodbye"
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("X-Kit", kit)
	_, _ = io.WriteString(w, body)
}

func (m *mock) json(w http.ResponseWriter, fail bool) {
	if fail {
		writeJSON(w, map[string]any{"name": "Bot", "count": 9, "ratio": 2, "active": false, "empty": "x",
			"meta": map[string]any{"a": 1}, "items": []any{map[string]any{"id": "i1"}}, "missing": 1})
		return
	}
	writeJSON(w, map[string]any{"name": "Kit", "count": 3, "ratio": 0.5, "active": true, "empty": "",
		"meta": map[string]any{}, "items": []any{map[string]any{"id": "i1"}, map[string]any{"id": "i2"}}})
}

func (m *mock) types(w http.ResponseWriter, fail bool) {
	if fail {
		writeJSON(w, map[string]any{"list": "x", "obj": []any{}, "none": 0})
		return
	}
	writeJSON(w, map[string]any{"list": []any{1}, "obj": map[string]any{"a": 1}, "none": nil})
}

// echo sends back what it got. In fail mode every value is "wrong".
func (m *mock) echo(w http.ResponseWriter, r *http.Request, fail bool) {
	body, _ := io.ReadAll(r.Body)
	out := map[string]any{"method": r.Method, "header": r.Header.Get("X-Echo"), "json": nil, "text": nil}
	q := map[string]any{}
	for k, v := range r.URL.Query() {
		q[k] = strings.Join(v, ",")
	}
	out["query"] = q
	var j any
	if json.Unmarshal(body, &j) == nil {
		out["json"] = j
	} else if len(body) > 0 {
		out["text"] = string(body)
	}
	if fail {
		for k := range q {
			q[k] = "wrong"
		}
		out["method"], out["header"], out["text"] = "wrong", "wrong", "wrong"
		out["json"] = map[string]any{"n": "wrong"}
	}
	writeJSON(w, out)
}

func (m *mock) token(w http.ResponseWriter, fail bool) {
	tok := "tok-123"
	if fail {
		tok = "tok-999"
	}
	w.Header().Set("X-Next", "/next")
	writeJSON(w, map[string]any{"token": tok})
}

// form is a small order form for the browser steps: a heading, a list,
// a text field, a select and two buttons. In fail mode the heading, the
// list and the error line are wrong.
func (m *mock) form(w http.ResponseWriter, fail bool) {
	heading, items, errLine := "Order form", `<li class="item">Tea</li><li class="item">Cake</li>`, ""
	if fail {
		heading, items, errLine = "Order", items+`<li class="item">Pie</li>`, `<p class="error">Out of stock</p>`
	}
	w.Header().Set("Content-Type", "text/html")
	_, _ = io.WriteString(w, `<!doctype html><title>Order</title><h1>`+heading+`</h1><ul>`+items+`</ul>`+errLine+
		`<form onsubmit="document.getElementById('out').textContent='Hello '+this.name.value+' ('+this.size.value+')';return false">`+
		`<label>Name <input name="name"></label>`+
		`<select name="size" data-testid="size"><option>Small</option><option>Large</option></select></form>`+
		`<p id="out" data-testid="out"></p>`+
		`<button onclick="document.getElementById('out').textContent='Cleared'">Reset</button>`)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

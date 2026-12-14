package health

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	schema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

func TestWaitHTTP(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	r := Wait(context.Background(), Probe{HTTP: srv.URL + "/healthz", Interval: 20 * time.Millisecond, Timeout: 2 * time.Second}, nil)
	if !r.Ready || n.Load() != 3 || r.Actual != "204" {
		t.Fatalf("got %+v after %d tries", r, n.Load())
	}
	// Never ready: the last answer is kept.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv2.Close()
	r = Wait(context.Background(), Probe{HTTP: srv2.URL, Interval: 20 * time.Millisecond, Timeout: 100 * time.Millisecond}, nil)
	if r.Ready || r.Actual != "500" {
		t.Fatalf("got %+v", r)
	}
}

func TestWaitStopsWhenTheProcessExits(t *testing.T) {
	exited := make(chan struct{})
	close(exited)
	start := time.Now()
	r := Wait(context.Background(), Probe{TCP: "127.0.0.1:1", Interval: 50 * time.Millisecond, Timeout: 10 * time.Second}, exited)
	if r.Ready || !r.Exited || time.Since(start) > 2*time.Second || r.Actual != "connection refused" {
		t.Fatalf("got %+v", r)
	}
}

// Something else answering on the port doesn't make a dead process ready.
func TestWaitPrefersTheExit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	exited := make(chan struct{})
	close(exited)
	r := Wait(context.Background(), Probe{HTTP: srv.URL, Timeout: time.Second}, exited)
	if r.Ready || !r.Exited {
		t.Fatalf("got %+v", r)
	}
}

func TestTryKinds(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if ok, _ := Try(context.Background(), Probe{TCP: l.Addr().String()}); !ok {
		t.Fatal("tcp should connect")
	}
	if ok, got := Try(context.Background(), Probe{Command: []string{"sh", "-c", "echo not yet; exit 1"}}); ok || got != "not yet" {
		t.Fatalf("command: %v %q", ok, got)
	}
	if ok, _ := Try(context.Background(), Probe{Command: []string{"true"}}); !ok {
		t.Fatal("true should pass")
	}
	if d := (Probe{HTTP: "http://x/healthz"}).Describe(); d != "GET http://x/healthz" {
		t.Fatal(d)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusFound)
	}))
	defer srv.Close()
	code, _, err := Get(context.Background(), srv.URL)
	if err != nil || code != 302 {
		t.Fatalf("got %d %v", code, err)
	}
}

func TestCheckSurface(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /":
			w.Write([]byte("<h1>Ad Tracer</h1>"))
		case "HEAD /api":
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	exp := func(status int, body string) *struct {
		Status       int    `json:"status,omitempty"`
		BodyContains string `json:"body_contains,omitempty"`
	} {
		return &struct {
			Status       int    `json:"status,omitempty"`
			BodyContains string `json:"body_contains,omitempty"`
		}{status, body}
	}
	s := CheckSurface(context.Background(), "ui", srv.URL, []stackfile.SurfaceCheck{
		{HTTP: "GET /", Expect: exp(200, "Ad Tracer")},
		{HTTP: "head /api", Expect: exp(204, "")},
		{HTTP: "/"},
		{Hurl: "tests/smoke/ui.hurl"},
	})
	if s.State != Healthy || len(s.Checks) != 4 || s.Checks[1].Check != "HEAD /api" || s.Checks[3].State != "not_checked" {
		b, _ := json.Marshal(s)
		t.Fatalf("got %s", b)
	}
	s = CheckSurface(context.Background(), "ui", srv.URL, []stackfile.SurfaceCheck{
		{HTTP: "GET /", Expect: exp(0, "Campaigns")},
		{HTTP: "GET /missing"},
	})
	if s.State != Failed || s.Checks[0].State != "failed" || s.Checks[1].Actual != 404 || !strings.Contains(s.Fix, "GET /") {
		b, _ := json.Marshal(s)
		t.Fatalf("got %s", b)
	}
	s = CheckSurface(context.Background(), "api", srv.URL, []stackfile.SurfaceCheck{{Hurl: "x.hurl"}})
	if s.State != "not_checked" || !strings.Contains(s.Fix, "M2") {
		t.Fatalf("hurl only: %+v", s)
	}
}

// A report built from these types passes the published schema.
func TestReportMatchesSchema(t *testing.T) {
	ready := MS(1500 * time.Millisecond)
	zero := 0
	r := &Report{Schema: SchemaID, Stack: "demo", Instance: "main", Healthy: false, TookMS: 2000,
		Docker:       &Docker{StartedByEnvstack: true, Version: "29.1.0"},
		Dependencies: []*Part{{Name: "postgres", Mode: "real", State: Healthy, URL: "postgres://127.0.0.1:5432", ReadyMS: ready}, {Name: "init", State: Completed, ExitCode: &zero}},
		Services:     []*Part{{Name: "api", State: Failed, Check: "GET /healthz", Expected: "2xx or 3xx", Actual: "connection refused", LogTail: []string{"boom"}, Fix: "read the log"}, {Name: "web", State: NotStarted, BlockedBy: "api"}},
		Surfaces:     []*Surface{{Name: "ui", State: "not_checked", Checks: []*SurfaceCheck{{Check: "GET /", State: "not_checked"}}}},
		Warnings:     []*Warning{{Part: "api", Message: "config files come in M3"}},
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	errs, err := schema.ValidateAs(SchemaID, b)
	if err != nil || len(errs) > 0 {
		t.Fatalf("%v %v\n%s", err, errs, b)
	}
}

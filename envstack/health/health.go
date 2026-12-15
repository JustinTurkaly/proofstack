// Package health runs readiness and surface checks and holds the health
// report (schema/envstack/report.v1.json).
package health

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Report is envstack.report/v1.
type Report struct {
	Schema       string     `json:"schema"`
	Stack        string     `json:"stack"`
	Instance     string     `json:"instance"`
	Healthy      bool       `json:"healthy"`
	TookMS       int64      `json:"took_ms"`
	Restarted    string     `json:"restarted,omitempty"`
	Reset        *Reset     `json:"reset,omitempty"`
	Dataset      string     `json:"dataset,omitempty"`
	Environment  string     `json:"environment,omitempty"`
	Timings      *Timings   `json:"timings,omitempty"`
	Docker       *Docker    `json:"docker,omitempty"`
	Driver       *Driver    `json:"driver,omitempty"`
	Dependencies []*Part    `json:"dependencies"`
	Services     []*Part    `json:"services"`
	Surfaces     []*Surface `json:"surfaces"`
	Warnings     []*Warning `json:"warnings"`
}

// SchemaID is the report's schema value.
const SchemaID = "envstack.report/v1"

// Timings says how long each layer took.
type Timings struct {
	DependenciesMS int64 `json:"dependencies_ms"`
	ServicesMS     int64 `json:"services_ms"`
	SurfacesMS     int64 `json:"surfaces_ms"`
}

// Docker is what the report says about the daemon.
type Docker struct {
	StartedByEnvstack bool   `json:"started_by_envstack"`
	Version           string `json:"version,omitempty"`
}

// Driver says how the dependencies run, and why that way.
type Driver struct {
	Name   string `json:"name"` // docker or native
	Reason string `json:"reason"`
	// Tools says where each native recipe's tools came from.
	Tools []Tool `json:"tools,omitempty"`
}

// Tool is one program a native recipe runs and where it came from.
type Tool struct {
	Part    string `json:"part"`
	Tool    string `json:"tool"`
	Version string `json:"version,omitempty"`
	// Source is system (found installed), cache (fetched by an earlier
	// up) or fetched (downloaded by this one).
	Source  string `json:"source"`
	Path    string `json:"path"`
	FetchMS *int64 `json:"fetch_ms,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// Part is a dependency or a service.
type Part struct {
	Name      string   `json:"name"`
	Mode      string   `json:"mode,omitempty"`
	State     string   `json:"state"`
	URL       string   `json:"url,omitempty"`
	ReadyMS   *int64   `json:"ready_ms,omitempty"`
	ExitCode  *int     `json:"exit_code,omitempty"`
	Check     string   `json:"check,omitempty"`
	Expected  any      `json:"expected,omitempty"`
	Actual    any      `json:"actual,omitempty"`
	LogTail   []string `json:"log_tail,omitempty"`
	Fix       string   `json:"fix,omitempty"`
	BlockedBy string   `json:"blocked_by,omitempty"`
}

// Part states.
const (
	Healthy    = "healthy"
	Running    = "running"
	Completed  = "completed"
	Failed     = "failed"
	NotStarted = "not_started"
	Stopped    = "stopped"
	// Stubbed is a stub that only sets config keys: nothing runs.
	Stubbed = "stubbed"
)

// Surface is one surface and its checks.
type Surface struct {
	Name   string          `json:"name"`
	State  string          `json:"state"` // healthy, failed or not_checked
	URL    string          `json:"url,omitempty"`
	Checks []*SurfaceCheck `json:"checks,omitempty"`
	Fix    string          `json:"fix,omitempty"`
}

// SurfaceCheck is one check's result.
type SurfaceCheck struct {
	Check    string `json:"check"`
	State    string `json:"state"` // passed, failed or not_checked
	Expected any    `json:"expected,omitempty"`
	Actual   any    `json:"actual,omitempty"`
	TookMS   *int64 `json:"took_ms,omitempty"`

	fix string // the surface's fix when this check fails first
}

// Warning is something worth knowing that didn't stop the stack.
type Warning struct {
	Part    string `json:"part,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// MS is a duration in whole milliseconds, for the report's *_ms fields.
func MS(d time.Duration) *int64 {
	ms := d.Milliseconds()
	return &ms
}

// Probe is one readiness check.
type Probe struct {
	HTTP     string   // a full URL; ready on any 2xx or 3xx, or on Status
	Method   string   // GET when empty
	Status   int      // the status wanted, when set
	Body     string   // text the body must contain, when set
	TCP      string   // host:port; ready when it accepts a connection
	Command  []string // ready when it exits 0
	Dir      string   // where the command runs
	Env      []string // the command's environment, or nil for Envstack's own
	Interval time.Duration
	Timeout  time.Duration
}

// Describe names the check for the report, like GET /healthz.
func (p Probe) Describe() string {
	switch {
	case p.HTTP != "":
		return p.method() + " " + p.HTTP
	case p.TCP != "":
		return "tcp " + p.TCP
	default:
		return strings.Join(p.Command, " ")
	}
}

func (p Probe) method() string {
	if p.Method == "" {
		return "GET"
	}
	return p.Method
}

// Expected is what the probe wants, for the report.
func (p Probe) Expected() string {
	switch {
	case p.HTTP == "":
		if p.TCP != "" {
			return "accepts a connection"
		}
		return "exit 0"
	case p.Status != 0 && p.Body != "":
		return fmt.Sprintf("%d with a body containing %q", p.Status, p.Body)
	case p.Status != 0:
		return fmt.Sprint(p.Status)
	case p.Body != "":
		return fmt.Sprintf("2xx or 3xx with a body containing %q", p.Body)
	}
	return "2xx or 3xx"
}

// Result is the outcome of waiting on a probe.
type Result struct {
	Ready  bool
	Took   time.Duration
	Actual string // what the last try saw, like "connection refused" or "503"
	Exited bool   // the process ended before it was ready
}

// Wait tries the probe every interval until it passes, the timeout runs
// out, or exited is closed (the process ended, so it never will pass).
func Wait(ctx context.Context, p Probe, exited <-chan struct{}) Result {
	if p.Interval <= 0 {
		p.Interval = 500 * time.Millisecond
	}
	if p.Timeout <= 0 {
		p.Timeout = 60 * time.Second
	}
	start := time.Now()
	deadline := start.Add(p.Timeout)
	var last string
	gone := func() bool {
		select {
		case <-exited:
			return true
		default:
			return false
		}
	}
	for {
		ok, actual := Try(ctx, p)
		if !ok {
			last = actual
		}
		// A probe can pass against something else on the same port while
		// the process itself has already died, so its exit comes first.
		if gone() {
			return Result{Took: time.Since(start), Actual: last, Exited: true}
		}
		if ok {
			return Result{Ready: true, Took: time.Since(start), Actual: actual}
		}
		wait := p.Interval
		if left := time.Until(deadline); left < wait {
			wait = left
		}
		if wait <= 0 {
			return Result{Took: time.Since(start), Actual: last, Exited: gone()}
		}
		select {
		case <-exited:
			return Result{Took: time.Since(start), Actual: last, Exited: true}
		case <-ctx.Done():
			return Result{Took: time.Since(start), Actual: ctx.Err().Error()}
		case <-time.After(wait):
		}
	}
}

// Try runs the probe once.
func Try(ctx context.Context, p Probe) (bool, string) {
	one := 2 * time.Second
	if p.Interval > one {
		one = p.Interval
	}
	ctx, cancel := context.WithTimeout(ctx, one)
	defer cancel()
	switch {
	case p.HTTP != "":
		code, body, err := Do(ctx, p.method(), p.HTTP)
		if err != nil {
			return false, err.Error()
		}
		if p.Status != 0 && code != p.Status || p.Status == 0 && (code < 200 || code >= 400) {
			return false, fmt.Sprint(code)
		}
		if p.Body != "" && !strings.Contains(body, p.Body) {
			return false, fmt.Sprintf("%d with a body without %q", code, p.Body)
		}
		return true, fmt.Sprint(code)
	case p.TCP != "":
		var d net.Dialer
		c, err := d.DialContext(ctx, "tcp", p.TCP)
		if err != nil {
			return false, shortNetErr(err)
		}
		c.Close()
		return true, "connected"
	case len(p.Command) > 0:
		cmd := exec.CommandContext(ctx, p.Command[0], p.Command[1:]...)
		cmd.Dir, cmd.Env = p.Dir, p.Env
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return false, lastLine(msg)
		}
		return true, "exit 0"
	}
	return false, "no check"
}

// client never follows redirects, so a 302 to a sign-in page reads as
// 302, and never uses a proxy, since the stack runs on this machine.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
}

// Get fetches url and returns its status and up to 64 KB of its body.
func Get(ctx context.Context, url string) (int, string, error) {
	return Do(ctx, http.MethodGet, url)
}

// Do sends a request with no body.
func Do(ctx context.Context, method, url string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", errors.New(shortNetErr(err))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, string(b), nil
}

// shortNetErr keeps the part of a network error a person reads, like
// "connection refused".
func shortNetErr(err error) string {
	s := err.Error()
	for _, k := range []string{"connection refused", "connection reset", "no such host", "i/o timeout", "context deadline exceeded", "EOF"} {
		if strings.Contains(s, k) {
			return k
		}
	}
	return s
}

func lastLine(s string) string {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

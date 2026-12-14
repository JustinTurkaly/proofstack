package health

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// SurfaceOptions says how surface checks run.
type SurfaceOptions struct {
	Dir      string        // where Hurl files are found and run
	Hurl     string        // the hurl binary, or "" when there is none
	HurlFix  string        // what to do when there is no hurl
	Deadline time.Duration // how long an http check retries; 10s when 0
}

// CheckSurface runs a surface's checks against its URL. An http check is
// tried every 500ms until it passes or the deadline runs out, and reports
// what its last try saw. A Hurl check runs once, with base_url set.
func CheckSurface(ctx context.Context, name, base string, checks []stackfile.SurfaceCheck, o SurfaceOptions) *Surface {
	if o.Deadline <= 0 {
		o.Deadline = 10 * time.Second
	}
	s := &Surface{Name: name, URL: base, State: Healthy}
	for _, c := range checks {
		var sc *SurfaceCheck
		if c.Hurl != "" {
			sc = checkHurl(ctx, base, c.Hurl, o)
		} else {
			sc = checkHTTP(ctx, base, c, o.Deadline)
		}
		s.Checks = append(s.Checks, sc)
		if sc.State == "failed" && s.State != Failed {
			s.State = Failed
			s.Fix = fmt.Sprintf("%s on %s: expected %v, got %v; read the logs of the service behind %s (envstack logs NAME)", sc.Check, name, sc.Expected, sc.Actual, base)
			if sc.fix != "" {
				s.Fix = sc.fix
			}
		}
	}
	if len(checks) == 0 {
		s.State = "not_checked"
	}
	return s
}

func checkHTTP(ctx context.Context, base string, c stackfile.SurfaceCheck, deadline time.Duration) *SurfaceCheck {
	method, path := stackfile.SplitMethod(c.HTTP)
	url := path
	if strings.HasPrefix(path, "/") {
		url = strings.TrimRight(base, "/") + path
	}
	sc := &SurfaceCheck{Check: method + " " + path}
	p := Probe{HTTP: url, Method: method, Interval: 500 * time.Millisecond, Timeout: deadline}
	if c.Expect != nil {
		p.Status, p.Body = c.Expect.Status, c.Expect.BodyContains
	}
	if p.Status != 0 {
		sc.Expected = p.Status
	} else {
		sc.Expected = "2xx"
		// A surface wants a 2xx; a ready check also takes a redirect.
		p.Status = -1
	}
	r := waitSurface(ctx, p)
	sc.TookMS = MS(r.Took)
	if p.Body != "" {
		sc.Expected = fmt.Sprintf("%v with a body containing %q", sc.Expected, p.Body)
	}
	if r.Ready {
		sc.State, sc.Actual = "passed", r.code
	} else {
		sc.State, sc.Actual = "failed", r.actual
	}
	return sc
}

type surfaceTry struct {
	Ready  bool
	Took   time.Duration
	code   any
	actual any
}

// waitSurface is Wait for a surface check, keeping the last status as a
// number so the report compares it with the expected one.
func waitSurface(ctx context.Context, p Probe) surfaceTry {
	start := time.Now()
	end := start.Add(p.Timeout)
	var last any
	for {
		one := min(5*time.Second, time.Until(end))
		if one < 200*time.Millisecond {
			one = 200 * time.Millisecond
		}
		tctx, cancel := context.WithTimeout(ctx, one)
		code, body, err := Do(tctx, p.Method, p.HTTP)
		cancel()
		ok := false
		switch {
		case err != nil:
			last = err.Error()
		case p.Status > 0 && code != p.Status, p.Status < 0 && (code < 200 || code > 299):
			last = code
		case p.Body != "" && !strings.Contains(body, p.Body):
			last = fmt.Sprintf("%d with a body without it", code)
		default:
			ok = true
		}
		if ok {
			return surfaceTry{Ready: true, Took: time.Since(start), code: code}
		}
		if time.Until(end) <= 0 || ctx.Err() != nil {
			return surfaceTry{Took: time.Since(start), actual: last}
		}
		select {
		case <-ctx.Done():
		case <-time.After(min(p.Interval, time.Until(end))):
		}
	}
}

func checkHurl(ctx context.Context, base, file string, o SurfaceOptions) *SurfaceCheck {
	sc := &SurfaceCheck{Check: "hurl " + file, Expected: "hurl --test exits 0"}
	if o.Hurl == "" {
		sc.State, sc.Actual = "failed", "hurl is not installed"
		sc.fix = o.HurlFix
		if sc.fix == "" {
			sc.fix = "install Hurl, or pin it under tools: hurl: in the stack file so Envstack fetches it"
		}
		return sc
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	start := time.Now()
	cmd := exec.CommandContext(ctx, o.Hurl, "--test", "--variable", "base_url="+strings.TrimRight(base, "/"), file)
	cmd.Dir = o.Dir
	out, err := cmd.CombinedOutput()
	sc.TookMS = MS(time.Since(start))
	if err == nil {
		sc.State, sc.Actual = "passed", "exit 0"
		return sc
	}
	sc.State = "failed"
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	sc.Actual = strings.Join(lines, "\n")
	if ee, ok := err.(*exec.ExitError); ok {
		sc.Actual = fmt.Sprintf("exit %d: %s", ee.ExitCode(), sc.Actual)
	}
	sc.fix = "run hurl --test --variable base_url=" + strings.TrimRight(base, "/") + " " + file + " to see the whole failure"
	return sc
}

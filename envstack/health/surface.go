package health

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// CheckSurface runs a surface's HTTP checks against its URL. Hurl checks
// come in M2 and are reported as not_checked until then.
func CheckSurface(ctx context.Context, name, base string, checks []stackfile.SurfaceCheck) *Surface {
	s := &Surface{Name: name, URL: base, State: Healthy}
	ran := 0
	for _, c := range checks {
		switch {
		case c.HTTP != "":
			sc := checkHTTP(ctx, base, c)
			ran++
			if sc.State == "failed" && s.State != Failed {
				s.State = Failed
				s.Fix = fmt.Sprintf("%s on %s answered %v, not %v; read the logs of the service behind %s (envstack logs NAME)", sc.Check, name, sc.Actual, sc.Expected, base)
			}
			s.Checks = append(s.Checks, sc)
		case c.Hurl != "":
			s.Checks = append(s.Checks, &SurfaceCheck{Check: "hurl " + c.Hurl, State: "not_checked"})
		}
	}
	if ran == 0 {
		s.State = "not_checked"
		if len(checks) > 0 {
			s.Fix = "Hurl surface checks run from M2 (envstack health); add an http check to check this surface now"
		}
	}
	return s
}

func checkHTTP(ctx context.Context, base string, c stackfile.SurfaceCheck) *SurfaceCheck {
	method, path := "GET", strings.TrimSpace(c.HTTP)
	if m, p, ok := strings.Cut(path, " "); ok {
		method, path = strings.ToUpper(m), strings.TrimSpace(p)
	}
	url := path
	if strings.HasPrefix(path, "/") {
		url = strings.TrimRight(base, "/") + path
	}
	sc := &SurfaceCheck{Check: method + " " + path, State: "passed"}
	want := 0
	if c.Expect != nil {
		want = c.Expect.Status
	}
	if want != 0 {
		sc.Expected = want
	} else {
		sc.Expected = "2xx"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	start := time.Now()
	code, body, err := Do(ctx, method, url)
	sc.TookMS = MS(time.Since(start))
	switch {
	case err != nil:
		sc.State, sc.Actual = "failed", err.Error()
	case want != 0 && code != want, want == 0 && (code < 200 || code > 299):
		sc.State, sc.Actual = "failed", code
	case c.Expect != nil && c.Expect.BodyContains != "" && !strings.Contains(body, c.Expect.BodyContains):
		sc.State = "failed"
		sc.Expected = fmt.Sprintf("a body containing %q", c.Expect.BodyContains)
		sc.Actual = "a body without it"
	default:
		sc.Actual = code
	}
	return sc
}

package sqlrun

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/JustinTurkaly/proofstack/core/live"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func ms(v float64) *float64 { return &v }

func TestJudgeSpeed(t *testing.T) {
	r := func(vs ...float64) []run.SpeedRound {
		var out []run.SpeedRound
		for _, v := range vs {
			out = append(out, run.SpeedRound{P50: ms(v)})
		}
		return out
	}
	e := plan.Expect{Subject: "p50", Op: "at_most", Value: json.RawMessage("20")}
	for name, tc := range map[string]struct {
		rounds []run.SpeedRound
		status string
		actual string
		noisy  bool
	}{
		"all hold":       {r(1, 2, 3), run.Passed, "2", false},
		"one bad round":  {r(1, 90, 3), run.Passed, "3", true},
		"one good round": {r(1, 90, 80), run.Failed, "80", true},
		"none hold":      {r(70, 90, 80), run.Failed, "80", false},
		"one round":      {r(20), run.Passed, "20", false},
	} {
		res, noisy := judgeSpeed(e, tc.rounds, 10)
		if res.Status != tc.status || string(res.Actual) != tc.actual || noisy != tc.noisy {
			t.Errorf("%s: %s %s noisy=%v", name, res.Status, res.Actual, noisy)
		}
	}
	// A round with nothing to measure can't be skipped over.
	if res, _ := judgeSpeed(e, append(r(1, 2), run.SpeedRound{}), 10); res.Status != run.Failed {
		t.Errorf("a round where all failed: %+v", res)
	}
}

func TestRoundNumbers(t *testing.T) {
	r := round(context.Background(), 100, 4, 0, time.Second, func(_ context.Context, i int) (time.Duration, error) {
		if i > 98 {
			return 0, errors.New("no")
		}
		return time.Duration(i) * time.Millisecond, nil
	})
	if *r.P50 != 50 || *r.P95 != 95 || *r.Max != 98 || *r.Mean != 49.5 || r.Errors != 2 || r.ErrorRate != 0.02 {
		t.Errorf("%+v p50=%v p95=%v max=%v mean=%v", r, *r.P50, *r.P95, *r.Max, *r.Mean)
	}
	if r.P99 != nil {
		t.Error("the 99th of 100 samples failed, so it has no time")
	}
}

func speedStep(t *testing.T, js string, vars map[string]string, mask *run.Masker) run.Step {
	t.Helper()
	l := NewLive()
	defer l.Close()
	return l.Speed(context.Background(), liveStep(t, js), vars, mask)
}

func TestSpeedRequest(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("n") == "" || r.Header.Get("X-Api-Key") != "key-key-key" {
			w.WriteHeader(400)
		}
		if hits.Add(1) <= 2 {
			w.WriteHeader(500) // only the warm-up sees these
		}
	}))
	defer srv.Close()
	step := `{"id":"S","kind":"speed","name":"n","speed":{"request":{"method":"GET","url":"{{u}}/?n={{sample}}","headers":[{"name":"X-Api-Key","value":"key-key-key"}]},"samples":4,"warmup":2,"concurrency":2},"expect":[{"subject":"max","op":"at_most","value":5000}]}`
	mask := run.NewMasker(nil)
	out := speedStep(t, step, map[string]string{"u": srv.URL}, mask)
	if out.Status != run.Passed || hits.Load() != 14 || out.Speed.FirstError != "" {
		t.Errorf("%+v %+v hits=%d", out, out.Speed, hits.Load())
	}
	if mask.Text("key-key-key") != run.Masked || len(mask.Values()) != 1 {
		t.Errorf("mask holds %q", mask.Values())
	}
	srv.Close()
	out = speedStep(t, step, map[string]string{"u": srv.URL}, run.NewMasker(nil))
	if out.Status != run.Failed || !strings.Contains(out.Error, "12 of 12 samples failed") || strings.Contains(out.Error, "?n=") {
		t.Errorf("%s", out.Error)
	}
	if out = speedStep(t, step, nil, run.NewMasker(nil)); out.Status != run.Errored || !strings.Contains(out.Error, "{{u}}") {
		t.Errorf("%+v", out)
	}
}

// A slow sample is cut off, and a started program and what it started are
// gone before the next sample.
func TestSpeedStopsWhatItStarts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	out := speedStep(t, `{"id":"S","kind":"speed","name":"n","speed":{"command":{"command":"sleep","args":["5"]},"samples":1,"rounds":1,"timeout_ms":50},"expect":[{"subject":"max","op":"at_most","value":1}]}`, nil, run.NewMasker(nil))
	if out.Status != run.Failed || !strings.Contains(out.Error, "took longer than 50ms") || out.DurationMs > 3000 {
		t.Errorf("%+v", out)
	}
	alive := filepath.Join(t.TempDir(), "alive")
	out = speedStep(t, `{"id":"S","kind":"speed","name":"n","speed":{"start":{"command":"sh","args":["-c","(while true; do date +%s%N > `+alive+`; sleep 0.02; done) & echo up; wait"],"ready_output":"up"},"samples":2,"rounds":1},"expect":[{"subject":"max","op":"at_most","value":3000}]}`, nil, run.NewMasker(nil))
	if out.Status != run.Passed {
		t.Fatalf("%+v", out)
	}
	a, _ := os.ReadFile(alive)
	time.Sleep(100 * time.Millisecond)
	if b, _ := os.ReadFile(alive); string(a) != string(b) {
		t.Error("the program's child is still running")
	}
}

// A failure in one round isn't outvoted by the rounds without one.
func TestErrorRateCountsEveryRound(t *testing.T) {
	e := plan.Expect{Subject: "error_rate", Op: "at_most", Value: json.RawMessage("0")}
	res, noisy := judgeSpeed(e, []run.SpeedRound{{}, {Errors: 3, ErrorRate: 0.3}, {}}, 10)
	if res.Status != run.Failed || string(res.Actual) != "0.1" || res.Message != "3 of 30 samples failed" || noisy {
		t.Errorf("%+v noisy=%v", res, noisy)
	}
}

// A long error is hidden before it is cut, so no half of a secret is left.
func TestSpeedErrorHidesBeforeItCuts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	key := strings.Repeat("s3cret", 20)
	out := speedStep(t, `{"id":"S","kind":"speed","name":"n","speed":{"command":{"command":"sh","args":["-c","echo $0 >&2; head -c 440 /dev/zero | tr '\\0' x >&2; exit 3","{{key}}"]},"samples":1,"rounds":1},"expect":[{"subject":"max","op":"at_most","value":9000}]}`,
		map[string]string{"key": key}, run.NewMasker([]string{key}))
	if out.Status != run.Failed || strings.Contains(out.Error, "cret") || !strings.Contains(out.Error, "exit status 3") || !strings.Contains(out.Error, "xxx") {
		t.Errorf("%s: %s", out.Status, out.Error)
	}
}

// Once the clients have heard too much, the step says so at once rather
// than wait out every sample left.
func TestSpeedStopsWhenTheTimelineIsFull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		if _, _, err := c.Read(r.Context()); err != nil {
			return
		}
		for range live.MaxRecords + 10 {
			if c.Write(r.Context(), websocket.MessageText, []byte("noise")) != nil {
				return
			}
		}
		_, _, _ = c.Read(r.Context())
	}))
	defer srv.Close()
	l := NewLive()
	defer l.Close()
	vars, mask := map[string]string{"url": srv.URL}, run.NewMasker(nil)
	if out, _ := l.Step(context.Background(), liveStep(t, `{"id":"S.1","kind":"live","name":"n","live":{"actions":[{"do":"open","client":"ana","url":"{{url}}"}]}}`), vars, mask); out.Status != run.Passed {
		t.Fatalf("%+v", out)
	}
	out := l.Speed(context.Background(), liveStep(t, `{"id":"S.2","kind":"speed","name":"n","speed":{"message":{"client":"ana","text":"m{{sample}}","to":["ana"],"match":{"payload":"m{{sample}}"}},"samples":20,"timeout_ms":20000},"expect":[{"subject":"max","op":"at_most","value":100}]}`), vars, mask)
	if out.Status != run.Errored || !strings.Contains(out.Error, "more than 10000 messages") || out.DurationMs > 15000 {
		t.Errorf("%+v", out)
	}
}

package sqlrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JustinTurkaly/proofstack/core/expect"
	"github.com/JustinTurkaly/proofstack/core/live"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// readyEvery is how often a start-up sample asks ready_url whether the
// program is up, and so how fine its times are.
const readyEvery = 5 * time.Millisecond

// Speed runs a speed step: a warm-up, then its rounds of samples, then its
// checks, each judged on the middle round's number. A sample that fails
// has no time; it counts in error_rate, and fails the step when no check
// is about error_rate, since a fast error is not fast.
func (l *Live) Speed(ctx context.Context, st plan.Step, vars map[string]string, mask *run.Masker) (out run.Step) {
	out = run.Step{ID: st.ID, Name: st.Name}
	start := time.Now()
	defer func() { out.DurationMs = time.Since(start).Milliseconds() }()
	if st.Speed == nil {
		out.Status, out.Error = run.Errored, "a speed step needs a speed field"
		return out
	}
	s := st.Speed.Defaults()
	if s.Message != nil {
		// The samples' own messages would drown the next live step's
		// timeline, so the run leaves them out of it.
		defer func() { l.shown = len(l.session.Records()) }()
	}
	one, err := l.sampler(s, vars, mask)
	if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(err.Error())
		return out
	}
	out.Speed = &run.Speed{Samples: s.Samples, Warmup: s.Warmup, Concurrency: s.Concurrency}
	if s.Message != nil {
		// Once the session is full no later message can be told apart from
		// one that never came, so the first sample to see that ends the step.
		var stop context.CancelFunc
		ctx, stop = context.WithCancel(ctx)
		defer stop()
		take := one
		one = func(ctx context.Context, i int) (time.Duration, error) {
			d, err := take(ctx, i)
			if l.session.Overflowed() {
				stop()
			}
			return d, err
		}
	}
	n := 0
	measure := func(count int) run.SpeedRound {
		r := round(ctx, count, s.Concurrency, n, time.Duration(s.TimeoutMs)*time.Millisecond, one)
		n += count
		if r.err != "" && out.Speed.FirstError == "" {
			out.Speed.FirstError = shorten(mask.Text(r.err))
		}
		return r.SpeedRound
	}
	if s.Warmup > 0 {
		measure(s.Warmup)
		out.Speed.FirstError = "" // a warm-up may fail; that is what it's for
	}
	for range s.Rounds {
		out.Speed.Rounds = append(out.Speed.Rounds, measure(s.Samples))
	}
	if l.session.Overflowed() {
		out.Status, out.Error = run.Errored, tooMany
		return out
	}
	if ctx.Err() != nil {
		out.Status, out.Error = run.Errored, "the run was stopped: "+ctx.Err().Error()
		return out
	}
	out.Status = run.Passed
	errorsJudged, failures := false, 0
	for _, r := range out.Speed.Rounds {
		failures += r.Errors
	}
	for _, e := range st.Expect {
		errorsJudged = errorsJudged || e.Subject == "error_rate"
		res, noisy := judgeSpeed(e, out.Speed.Rounds, s.Samples)
		out.Speed.Noisy = out.Speed.Noisy || noisy
		if res.Status != run.Passed {
			out.Status = run.Failed
		}
		out.Expects = append(out.Expects, res)
	}
	if failures > 0 && !errorsJudged {
		out.Status = run.Failed
		out.Error = fmt.Sprintf("%d of %s failed, first with: %s", failures, plural(s.Samples*s.Rounds, "sample"), out.Speed.FirstError)
	}
	return out
}

// judgeSpeed holds the middle round's number to a limit. noisy says the
// rounds didn't agree about it. An error rate is of every sample in every
// round: a failure is not noise, so a round without one can't excuse it.
func judgeSpeed(e plan.Expect, rounds []run.SpeedRound, samples int) (res run.ExpectResult, noisy bool) {
	res = run.ExpectResult{Subject: e.Subject, Op: e.Op, Expected: e.Value, Status: run.Failed}
	if e.Subject == "error_rate" && len(rounds) > 0 {
		failed, taken := 0, samples*len(rounds)
		for _, r := range rounds {
			failed += r.Errors
		}
		rate := float64(failed) / float64(max(taken, 1))
		res.Actual = json.RawMessage(number(rate))
		if expect.Check(e.Op, e.Value, false, rate).Passed {
			res.Status = run.Passed
		}
		res.Message = fmt.Sprintf("%d of %s failed", failed, plural(taken, "sample"))
		return res, false
	}
	var got []float64
	var each []string
	held := 0
	for _, r := range rounds {
		v, ok := r.Value(e.Subject)
		if !ok {
			res.Message = fmt.Sprintf("too many samples failed in a round to measure %s", e.Subject)
			return res, false
		}
		got = append(got, v)
		each = append(each, number(v))
		if expect.Check(e.Op, e.Value, false, v).Passed {
			held++
		}
	}
	if len(got) == 0 {
		res.Message = "nothing was measured"
		return res, false
	}
	slices.Sort(got)
	mid := got[len(got)/2]
	res.Actual = json.RawMessage(number(mid))
	if expect.Check(e.Op, e.Value, false, mid).Passed {
		res.Status = run.Passed
	}
	noisy = held > 0 && held < len(rounds)
	if len(rounds) > 1 {
		res.Message = "the middle of " + strings.Join(each, ", ")
	}
	return res, noisy
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// sampler is one sample: it gives how long the thing took. i is the
// sample's number, from 1, for {{sample}}.
type sampler func(ctx context.Context, i int) (time.Duration, error)

type roundResult struct {
	run.SpeedRound
	err string
}

// round takes count samples, some at once, and sums them up.
func round(ctx context.Context, count, workers, before int, timeout time.Duration, one sampler) roundResult {
	var mu sync.Mutex
	var times []float64
	var res roundResult
	next := 0
	start := time.Now()
	var wg sync.WaitGroup
	for range min(workers, count) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if next >= count || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				next++
				i := before + next
				mu.Unlock()
				sctx, cancel := context.WithTimeout(ctx, timeout)
				d, err := one(sctx, i)
				if err != nil && errors.Is(sctx.Err(), context.DeadlineExceeded) {
					err = fmt.Errorf("took longer than %s", timeout)
				}
				cancel()
				mu.Lock()
				if err != nil {
					res.Errors++
					if res.err == "" {
						res.err = err.Error()
					}
				} else {
					times = append(times, float64(d.Microseconds())/1000)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	took := time.Since(start).Seconds()
	res.ErrorRate = thousandths(float64(res.Errors) / float64(max(count, 1)))
	if len(times) == 0 {
		return res
	}
	slices.Sort(times)
	sum := 0.0
	for _, t := range times {
		sum += t
	}
	at := func(subject string, p float64) *float64 {
		// The nearest rank among all the samples: the smallest time that p
		// of them beat or matched. A failed one ranks as the slowest, so
		// where the rank falls on one there is no number to give.
		i := max(int(math.Ceil(p*float64(count)))-1, 0)
		if count < plan.SamplesFor[subject] || i >= len(times) {
			return nil
		}
		return &times[i]
	}
	mean, high := thousandths(sum/float64(len(times))), times[len(times)-1]
	res.P50, res.P95, res.P99 = at("p50", 0.50), at("p95", 0.95), at("p99", 0.99)
	res.Mean, res.Max = &mean, &high
	res.PerSecond = thousandths(float64(len(times)) / took)
	return res
}

func thousandths(v float64) float64 { return math.Round(v*1000) / 1000 }

// sampler makes the function that takes one sample of what the step
// measures.
func (l *Live) sampler(s plan.Speed, vars map[string]string, mask *run.Masker) (sampler, error) {
	with := func(i int) *filler {
		all := make(map[string]string, len(vars)+1)
		for k, v := range vars {
			all[k] = v
		}
		all["sample"] = strconv.Itoa(i)
		return &filler{vars: all}
	}
	unset := func(f *filler) error {
		if f.unset != "" {
			return fmt.Errorf("the step uses {{%s}}, which no var or earlier capture set", f.unset)
		}
		return nil
	}
	switch {
	case s.Request != nil:
		// Its own client, so no other step's idle connections speed it up,
		// with room for every worker to keep its connection.
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConnsPerHost = s.Concurrency
		client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		f := with(0)
		if fillRequest(*s.Request, f, mask); f.unset != "" {
			return nil, unset(f)
		}
		return func(ctx context.Context, i int) (time.Duration, error) {
			return timeRequest(ctx, client, fillRequest(*s.Request, with(i), mask))
		}, nil
	case s.Command != nil:
		f := with(0)
		if fillCLI(*s.Command, f, mask); f.unset != "" {
			return nil, unset(f)
		}
		return func(ctx context.Context, i int) (time.Duration, error) {
			return timeCommand(ctx, fillCLI(*s.Command, with(i), mask))
		}, nil
	case s.Start != nil:
		f := with(0)
		if fillCLI(s.Start.CLI(), f, mask); f.unset == "" {
			f.text(s.Start.ReadyURL + s.Start.ReadyOutput)
		}
		if f.unset != "" {
			return nil, unset(f)
		}
		return func(ctx context.Context, i int) (time.Duration, error) {
			f := with(i)
			return timeStart(ctx, fillCLI(s.Start.CLI(), f, mask), f.text(s.Start.ReadyURL), f.text(s.Start.ReadyOutput))
		}, nil
	case s.Message != nil:
		m := *s.Message
		if _, err := fillAction(m.Action(), with(0).vars, mask); err != nil {
			return nil, err
		}
		f := with(0)
		for _, v := range m.Match {
			f.json(v)
		}
		if f.unset != "" {
			return nil, unset(f)
		}
		return func(ctx context.Context, i int) (time.Duration, error) { return l.timeMessage(ctx, m, with(i), mask) }, nil
	}
	return nil, errors.New("a speed step measures one of request, command, start and message")
}

func fillRequest(r plan.Request, f *filler, mask *run.Masker) plan.Request {
	r.URL = f.text(r.URL)
	pairs := func(ps []plan.Pair) []plan.Pair {
		out := make([]plan.Pair, len(ps))
		for i, p := range ps {
			out[i] = plan.Pair{Name: p.Name, Value: f.text(p.Value)}
			if run.SecretName(p.Name) {
				mask.AddOnce(out[i].Value)
			}
		}
		return out
	}
	r.Headers, r.Query = pairs(r.Headers), pairs(r.Query)
	if r.Body != nil {
		b := *r.Body
		b.Text = f.text(b.Text)
		if len(b.JSON) > 0 {
			b.JSON = f.json(b.JSON)
		}
		r.Body = &b
	}
	return r
}

func fillCLI(c plan.CLI, f *filler, mask *run.Masker) plan.CLI {
	c.Command, c.Dir = f.text(c.Command), f.text(c.Dir)
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		args[i] = f.text(a)
	}
	env := make([]plan.Pair, len(c.Env))
	for i, p := range c.Env {
		env[i] = plan.Pair{Name: p.Name, Value: f.text(p.Value)}
		if run.SecretName(p.Name) {
			mask.AddOnce(env[i].Value)
		}
	}
	c.Args, c.Env = args, env
	return c
}

// timeRequest times one request, from its start until its whole answer is
// read. A status of 400 or more is a failure.
func timeRequest(ctx context.Context, client *http.Client, r plan.Request) (time.Duration, error) {
	var body io.Reader
	isJSON := false
	if r.Body != nil {
		if len(r.Body.JSON) > 0 {
			body, isJSON = bytes.NewReader(r.Body.JSON), true
		} else {
			body = strings.NewReader(r.Body.Text)
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return 0, errors.New("the request's method or url is not usable")
	}
	if isJSON {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Host") {
			req.Host = h.Value
			continue
		}
		req.Header.Set(h.Name, h.Value)
	}
	if len(r.Query) > 0 {
		q := req.URL.Query()
		for _, p := range r.Query {
			q.Add(p.Name, p.Value)
		}
		req.URL.RawQuery = q.Encode()
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error // it quotes the address, with any key in it
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, err
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return 0, err
	}
	took := time.Since(start)
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	return took, nil
}

func command(ctx context.Context, c plan.CLI) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Command, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = os.Environ()
	for _, p := range c.Env {
		cmd.Env = append(cmd.Env, p.Name+"="+p.Value)
	}
	ownGroup(cmd)
	return cmd
}

// timeCommand times one command, from launch to exit. Any exit but 0 is a
// failure.
func timeCommand(ctx context.Context, c plan.CLI) (time.Duration, error) {
	cmd := command(ctx, c)
	var tail tailBuffer
	cmd.Stdout, cmd.Stderr = io.Discard, &tail
	start := time.Now()
	err := cmd.Run()
	took := time.Since(start)
	if err != nil {
		return 0, fmt.Errorf("%s: %v%s", c.Command, err, tail.said())
	}
	return took, nil
}

// timeStart times a program from launch until it is ready, then stops it
// and waits for it to go, so the next sample starts clean.
func timeStart(ctx context.Context, c plan.CLI, readyURL, readyOutput string) (time.Duration, error) {
	if readyURL != "" && answers(ctx, readyURL) {
		return 0, errors.New("something already answers at ready_url, so it can't show when this program is up")
	}
	cmd := command(context.WithoutCancel(ctx), c)
	var tail tailBuffer
	seen := &watcher{want: readyOutput, found: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = io.MultiWriter(&tail, seen), io.MultiWriter(&tail, seen)
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("%s: %v", c.Command, err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	defer stopGroup(cmd, exited)
	ready := seen.found
	if readyURL != "" {
		up := make(chan struct{})
		pctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			for pctx.Err() == nil {
				if answers(pctx, readyURL) {
					close(up)
					return
				}
				sleep(pctx, readyEvery)
			}
		}()
		ready = up
	}
	select {
	case <-ready:
		return time.Since(start), nil
	case <-exited:
		return 0, fmt.Errorf("%s exited before it was ready%s", c.Command, tail.said())
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

var readyClient = &http.Client{Transport: &http.Transport{DisableKeepAlives: true, Proxy: http.ProxyFromEnvironment}}

func answers(ctx context.Context, u string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	resp, err := readyClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}

// timeMessage times one live message: from the send until the last of its
// listeners has it.
func (l *Live) timeMessage(ctx context.Context, m plan.SpeedMessage, f *filler, mask *run.Masker) (time.Duration, error) {
	a, err := fillAction(m.Action(), f.vars, mask)
	if err != nil {
		return 0, err
	}
	want := map[string]json.RawMessage{}
	for k, v := range m.Match {
		want[k] = f.json(v)
	}
	from := len(l.session.Records())
	sent := l.session.Now()
	left := time.Hour
	if d, ok := ctx.Deadline(); ok {
		left = time.Until(d)
	}
	if err := l.session.Do(ctx, a, left); err != nil {
		return 0, err
	}
	last := sent
	for _, to := range m.To {
		r, ok := l.session.Await(ctx, from, func(r live.Record) bool {
			return r.Client == to && r.Dir == live.In && len(fieldDiffs(jsonReady(r.Fields()), want)) == 0
		})
		if !ok {
			if l.session.Overflowed() {
				return 0, errors.New(tooMany)
			}
			return 0, fmt.Errorf("%s never got it", to)
		}
		last = max(last, r.At)
	}
	return last - sent, nil
}

// watcher closes found once what is written to it holds want.
type watcher struct {
	mu    sync.Mutex
	want  string
	buf   string
	done  bool
	found chan struct{}
}

func (w *watcher) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.want == "" || w.done {
		return len(b), nil
	}
	w.buf += string(b)
	if strings.Contains(w.buf, w.want) {
		w.done = true
		close(w.found)
	} else if n := len(w.buf) - len(w.want); n > 0 {
		w.buf = w.buf[n:]
	}
	return len(b), nil
}

// tailBuffer keeps the end of what a program printed, for its error. It
// keeps more than an error shows, so a secret isn't cut in two before it is
// hidden.
type tailBuffer struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuffer) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, b...)
	if n := len(t.b) - 4096; n > 0 {
		t.b = t.b[n:]
	}
	return len(b), nil
}

func (t *tailBuffer) said() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s := strings.TrimSpace(string(t.b)); s != "" {
		return ", saying: " + s
	}
	return ""
}

// shorten keeps the start of a long error, which says what failed, and its
// end, which says how.
func shorten(s string) string {
	r := []rune(s)
	if len(r) <= 700 {
		return s
	}
	return string(r[:150]) + " … " + string(r[len(r)-500:])
}

// DescribeSpeed says what a speed step measures, in one line.
func DescribeSpeed(s plan.Speed) string {
	s = HidePlan(plan.Step{Speed: &s}).Speed.Defaults()
	var what string
	switch {
	case s.Request != nil:
		what = strings.ToUpper(s.Request.Method) + " " + s.Request.URL
	case s.Command != nil:
		what = strings.TrimSpace(s.Command.Command + " " + strings.Join(s.Command.Args, " "))
	case s.Start != nil:
		what = "start-up of " + strings.TrimSpace(s.Start.Command+" "+strings.Join(s.Start.Args, " "))
	case s.Message != nil:
		what = "a message from " + s.Message.Client + " to " + strings.Join(s.Message.To, " and ")
	}
	what += fmt.Sprintf(", %s of %s", plural(s.Rounds, "round"), plural(s.Samples, "sample"))
	if s.Concurrency > 1 {
		what += fmt.Sprintf(", %d at once", s.Concurrency)
	}
	return what
}

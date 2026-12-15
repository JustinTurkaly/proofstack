package replay

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/JustinTurkaly/proofstack/core/replay/dlv"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Defaults for Options, each with a run flag.
const (
	DefaultMaxStops    = 2000
	DefaultMaxDuration = 20 * time.Second
	DefaultMaxRequests = 200
	maxVars            = 24
	sourceContext      = 6
	entryFunc          = "net/http.serverHandler.ServeHTTP"
	namePrefix         = "proofstack"
)

// DefaultSkipPaths are requests nobody wants stepped: health and metrics.
var DefaultSkipPaths = []string{"/health", "/healthz", "/readyz", "/livez", "/ready", "/metrics"}

// Options say what to record and how much.
type Options struct {
	Service string
	// Addr is the headless Delve server, on the loopback interface.
	Addr string
	// Module is the Go module path of the service's own code.
	Module string
	// SourceDir is where the module's files are when the paths Delve
	// reports aren't readable here (a container). Optional.
	SourceDir   string
	MaxStops    int
	MaxDuration time.Duration
	MaxRequests int
	SkipPaths   []string
	// Entry, when set, is a pattern of the module's function names that
	// also start a recording, such as a Pulsar consumer's handler.
	Entry string
	// Mask hides the run's secret values wherever they show up.
	Mask *run.Masker
	// Log gets one line per problem that doesn't stop the run.
	Log io.Writer
}

func (o *Options) defaults() {
	if o.MaxStops <= 0 {
		o.MaxStops = DefaultMaxStops
	}
	if o.MaxDuration <= 0 {
		o.MaxDuration = DefaultMaxDuration
	}
	if o.MaxRequests <= 0 {
		o.MaxRequests = DefaultMaxRequests
	}
	if o.SkipPaths == nil {
		o.SkipPaths = DefaultSkipPaths
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
}

// CheckAddr refuses a Delve address that isn't on this machine's loopback:
// Delve's API runs code in the service, so it must never cross a network.
func CheckAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%q is not host:port", addr)
	}
	if host == "localhost" {
		// Only if every address the name has here is loopback.
		addrs, err := net.LookupHost(host)
		if err != nil || len(addrs) == 0 {
			return fmt.Errorf("could not look up localhost; use 127.0.0.1")
		}
		for _, a := range addrs {
			if ip := net.ParseIP(a); ip == nil || !ip.IsLoopback() {
				return fmt.Errorf("localhost resolves to %s here, which is not loopback; use 127.0.0.1", a)
			}
		}
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("%s is not a loopback address; Delve must listen on 127.0.0.1 (publish a container's port as 127.0.0.1:PORT:PORT)", host)
	}
	return nil
}

// Recorder follows each request the service handles while a run goes on.
type Recorder struct {
	opts   Options
	c      *dlv.Client
	render Renderer

	entry dlv.Breakpoint
	// hasHTTP is false for a service with --replay-entry that serves no
	// HTTP: then only its entries start a recording.
	hasHTTP bool
	// full is set once --replay-max-requests is reached: nothing more is
	// recorded, so every entry stays off.
	full   bool
	modBPs []dlv.Breakpoint
	// entries are the module breakpoints that start a message recording,
	// by breakpoint ID.
	entries map[int]bool
	stop    atomic.Bool
	done    chan struct{}
	mu      sync.Mutex
	out     *Replay
	loopErr error
	// errAfterStop is set when loopErr came after Stop was asked for, as
	// the halt and close that end a run make calls fail.
	errAfterStop bool
}

// ErrEntry is returned by Start when --replay-entry isn't a pattern or
// matches no function of the module.
var ErrEntry = errors.New("bad --replay-entry")

// Start connects to Delve, sets the breakpoints and lets the service run.
// Call Stop when the run is over.
func Start(opts Options) (*Recorder, error) {
	opts.defaults()
	if err := CheckAddr(opts.Addr); err != nil {
		return nil, err
	}
	if opts.Module == "" {
		return nil, errors.New("give the service's Go module path with --replay-module")
	}
	var entryRE *regexp.Regexp
	if opts.Entry != "" {
		var err error
		if entryRE, err = regexp.Compile(opts.Entry); err != nil {
			return nil, fmt.Errorf("%w: %q is not a pattern: %v", ErrEntry, opts.Entry, err)
		}
	}
	c, err := dlv.Dial(opts.Addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("could not reach Delve at %s: %w", opts.Addr, err)
	}
	r := &Recorder{opts: opts, c: c, render: Renderer{Mask: opts.Mask}, done: make(chan struct{}), entries: map[int]bool{},
		out: &Replay{Schema: Schema, Service: opts.Service, Module: opts.Module, Requests: []Request{}}}
	if err := r.setup(entryRE); err != nil {
		r.release()
		return nil, err
	}
	go r.loop()
	return r, nil
}

func (r *Recorder) setup(entryRE *regexp.Regexp) error {
	st, err := r.c.State()
	if err != nil {
		return fmt.Errorf("no answer from Delve: %w", err)
	}
	if st.Exited {
		return errors.New("the service under Delve has exited")
	}
	if st.Running {
		if _, err := r.c.Halt(); err != nil {
			return fmt.Errorf("could not pause the service: %w", err)
		}
	}
	// Breakpoints a run that died left behind.
	bps, err := r.c.ListBreakpoints()
	if err != nil {
		return err
	}
	for _, bp := range bps {
		if strings.HasPrefix(bp.Name, namePrefix) {
			_ = r.c.ClearBreakpoint(bp.ID)
		}
	}
	entry, err := r.c.CreateBreakpoint(dlv.Breakpoint{Name: namePrefix + "entry", FunctionName: entryFunc})
	switch {
	case err == nil:
		r.entry, r.hasHTTP = *entry, true
	case entryRE == nil:
		return fmt.Errorf("could not break on %s (is this a net/http server?): %w", entryFunc, err)
	}
	funcs, err := r.c.ListFunctions("^(" + regexp.QuoteMeta(r.opts.Module) + `/|main\.)`)
	if err != nil {
		return err
	}
	for i, f := range funcs {
		if skipFunc(f) {
			continue
		}
		isEntry := entryRE != nil && (entryRE.MatchString(f) || entryRE.MatchString(strings.TrimPrefix(f, r.opts.Module+"/")))
		bp, err := r.c.CreateBreakpoint(dlv.Breakpoint{Name: fmt.Sprintf("%sf%d", namePrefix, i), FunctionName: f, Disabled: !isEntry})
		if err != nil {
			continue // no code for it in this build
		}
		r.modBPs = append(r.modBPs, *bp)
		if isEntry {
			r.entries[bp.ID] = true
		}
	}
	if len(r.modBPs) == 0 {
		return fmt.Errorf("found no functions of module %s in the service; check --replay-module and that it was built with -gcflags=all=\"-N -l\"", r.opts.Module)
	}
	if entryRE != nil && len(r.entries) == 0 {
		return fmt.Errorf("%w: no function of module %s matches %q", ErrEntry, r.opts.Module, r.opts.Entry)
	}
	return nil
}

func skipFunc(f string) bool {
	return strings.HasSuffix(f, ".init") || strings.HasSuffix(f, "-fm") || strings.Contains(f, ".init.") || f == "main.main"
}

func (r *Recorder) inModule(fn string) bool {
	return strings.HasPrefix(fn, r.opts.Module+"/") || strings.HasPrefix(fn, r.opts.Module+".") || strings.HasPrefix(fn, "main.")
}

// loop waits for requests until Stop.
func (r *Recorder) loop() {
	defer close(r.done)
	for !r.stop.Load() {
		st, err := r.c.Continue()
		if err != nil {
			r.loopErr, r.errAfterStop = err, r.stop.Load()
			return
		}
		if r.stop.Load() {
			return
		}
		if st.Exited {
			r.loopErr = fmt.Errorf("the service exited (status %d) during the run", st.ExitStatus)
			return
		}
		th := st.CurrentThread
		if th == nil || th.Breakpoint == nil {
			continue
		}
		switch {
		case r.hasHTTP && th.Breakpoint.ID == r.entry.ID:
			r.request(th.GoroutineID, nil)
		case r.entries[th.Breakpoint.ID]:
			r.request(th.GoroutineID, th)
		}
	}
}

// Fields a consumer's message is read for, tried on each argument. Only the
// topic and the traceparent property are ever read.
var (
	topicFields = []string{"topic", "Topic"}
	traceFields = []string{`properties["traceparent"]`, `Properties["traceparent"]`, `properties["Traceparent"]`, `Header["Traceparent"][0]`}
)

// startedTrace is the trace a handler started itself, when the request came
// with none: the first value of a variable named traceparent that is one.
func startedTrace(stops []Stop) string {
	for _, s := range stops {
		for _, v := range s.Vars {
			if strings.EqualFold(v.Name, "traceparent") {
				if id := TraceID(strings.Trim(v.Value, `"`)); id != "" {
					return id
				}
			}
		}
	}
	return ""
}

// TraceID is the trace ID of a W3C traceparent ("00-TRACE-SPAN-FLAGS"), or
// "" when it isn't one.
func TraceID(traceparent string) string {
	p := strings.Split(strings.TrimSpace(traceparent), "-")
	// Version 00 has exactly four parts; a later version may add more.
	// ff is never valid, and neither is an all-zero trace or span ID.
	if len(p) < 4 || !lowerHex(p[0], 2) || p[0] == "ff" || (p[0] == "00" && len(p) != 4) ||
		!lowerHex(p[1], 32) || strings.Trim(p[1], "0") == "" ||
		!lowerHex(p[2], 16) || strings.Trim(p[2], "0") == "" || !lowerHex(p[3], 2) {
		return ""
	}
	return p[1]
}

// lowerHex says s is n lowercase hex digits.
func lowerHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// request follows one request on goroutine g from ServeHTTP to its return,
// or, when at is the thread stopped at a consumer function (--replay-entry),
// one message from that function's first line to its return.
func (r *Recorder) request(g int64, at *dlv.Thread) {
	scope := dlv.Scope{GoroutineID: g}
	field := func(expr string) string {
		v, err := r.c.Eval(scope, expr, loadConfig)
		if err != nil || v.Unreadable != "" || v.Kind != dlv.KindString {
			return ""
		}
		return v.Value
	}
	var method, path, kind, entry, topic, trace string
	if at == nil {
		method, path = field("req.Method"), field("req.URL.Path")
		for _, p := range r.opts.SkipPaths {
			if path == p {
				return
			}
		}
		trace = TraceID(field(`req.Header["Traceparent"][0]`))
	} else {
		kind, entry = KindMessage, strings.TrimPrefix(at.FuncName(), r.opts.Module+"/")
		topic, trace = r.message(scope, at.FuncName())
	}
	// A path can carry a secret (/orders/{{token}}). A masked segment still
	// matches the plan's {{var}} segment, so mask it before it is kept.
	path = MaskText(r.opts.Mask, path)
	r.mu.Lock()
	n := len(r.out.Requests)
	r.mu.Unlock()
	if n >= r.opts.MaxRequests {
		r.out.Note = fmt.Sprintf("stopped recording after %d requests", r.opts.MaxRequests)
		r.full = true
		r.setHTTP(true)
		for _, bp := range r.modBPs {
			if r.entries[bp.ID] {
				_ = r.c.AmendBreakpoint(withState(bp, true, ""))
			}
		}
		return
	}
	req := Request{Seq: n + 1, Kind: kind, Entry: entry, Topic: MaskText(r.opts.Mask, topic), TraceID: trace,
		Method: method, Path: path, StartedAt: time.Now().UTC(), Stops: []Stop{}}
	if at == nil {
		req.StepHeader = field(`req.Header["Proofstack-Step"][0]`)
	}
	frames, err := r.c.Stacktrace(g, 64)
	if err != nil {
		return
	}
	base := len(frames)
	r.arm(g)
	defer r.disarm()

	start := time.Now()
	deadline := start.Add(r.opts.MaxDuration)
	var st *dlv.State
	if at == nil {
		st, err = r.c.StepOut()
	} else {
		// Already on the consumer function's first line: keep it and step.
		r.addStop(&req, g, at, 0)
		st, err = r.c.Step()
	}
	for err == nil && !r.stop.Load() {
		if st.Exited {
			req.Note = "the service exited during this request"
			break
		}
		if st.NextInProgress {
			// A module breakpoint stopped the step out; carry on from here.
			if err = r.c.CancelNext(); err != nil {
				break
			}
		}
		th := st.CurrentThread
		if th == nil || th.GoroutineID != g {
			req.Note = "the request's goroutine stopped being followable; recording ended there"
			break
		}
		if frames, err = r.c.Stacktrace(g, 128); err != nil {
			break
		}
		if len(frames) < base {
			break // ServeHTTP returned: the request is done
		}
		if r.inModule(th.FuncName()) {
			if len(req.Stops) >= r.opts.MaxStops {
				req.Truncated, req.Note = true, fmt.Sprintf("cut at %d steps (--replay-max-steps)", r.opts.MaxStops)
				break
			}
			r.addStop(&req, g, th, len(frames)-base)
			if time.Now().After(deadline) {
				req.Truncated, req.Note = true, fmt.Sprintf("cut after %s of stepping (--replay-max-time)", r.opts.MaxDuration)
				break
			}
			st, err = r.c.Step()
		} else {
			if time.Now().After(deadline) {
				req.Truncated, req.Note = true, fmt.Sprintf("cut after %s of stepping (--replay-max-time)", r.opts.MaxDuration)
				break
			}
			st, err = r.c.StepOut()
		}
	}
	if err != nil {
		req.Truncated, req.Note = true, "Delve stopped answering while stepping: "+err.Error()
	}
	if s, e := r.c.State(); e == nil && s.NextInProgress {
		_ = r.c.CancelNext()
	}
	req.DurationMs = time.Since(start).Milliseconds()
	if req.TraceID == "" {
		req.TraceID = startedTrace(req.Stops)
	}
	normalizeDepth(req.Stops)
	r.mu.Lock()
	r.out.Requests = append(r.out.Requests, req)
	r.mu.Unlock()
}

// message reads the topic and the traceparent property of the message a
// consumer function was handed, trying each argument but the receiver.
// Pulsar's Go client keeps them in its message's topic and properties.
func (r *Recorder) message(scope dlv.Scope, fn string) (topic, trace string) {
	args, err := r.c.Args(scope, dlv.LoadConfig{MaxVariableRecurse: 0, MaxStringLen: 1})
	if err != nil {
		return "", ""
	}
	method := !strings.Contains(fn, ".func") && (strings.Contains(fn, ").") || strings.Count(shortFunc(fn), ".") >= 2)
	str := func(expr string) string {
		v, err := r.c.Eval(scope, expr, loadConfig)
		if err != nil || v.Unreadable != "" || v.Kind != dlv.KindString {
			return ""
		}
		return v.Value
	}
	for i, a := range args {
		if (method && i == 0) || strings.HasPrefix(a.Name, "~") || a.Name == "" {
			continue
		}
		if trace == "" {
			if a.Name == "traceparent" {
				trace = TraceID(str(a.Name))
			}
			for _, f := range traceFields {
				if trace == "" {
					trace = TraceID(str(a.Name + "." + f))
				}
			}
		}
		if topic == "" {
			if a.Name == "topic" {
				topic = str(a.Name)
			}
			for _, f := range topicFields {
				if topic == "" {
					topic = str(a.Name + "." + f)
				}
			}
		}
	}
	return topic, trace
}

// arm follows goroutine g: module breakpoints on for g only, entry off.
func (r *Recorder) arm(g int64) {
	cond := fmt.Sprintf("runtime.curg.goid == %d", g)
	r.setHTTP(true)
	for _, bp := range r.modBPs {
		if err := r.c.AmendBreakpoint(withState(bp, false, cond)); err != nil {
			fmt.Fprintf(r.opts.Log, "replay: could not arm %s: %v\n", bp.FunctionName, err)
		}
	}
}

// disarm goes back to waiting: module breakpoints off but the consumer
// entries, which wait for the next message, and the HTTP entry on.
func (r *Recorder) disarm() {
	for _, bp := range r.modBPs {
		_ = r.c.AmendBreakpoint(withState(bp, r.full || !r.entries[bp.ID], ""))
	}
	r.setHTTP(r.full)
}

// setHTTP turns the HTTP entry off (disabled) or on, when there is one.
func (r *Recorder) setHTTP(disabled bool) {
	if r.hasHTTP {
		_ = r.c.AmendBreakpoint(withState(r.entry, disabled, ""))
	}
}

func withState(bp dlv.Breakpoint, disabled bool, cond string) dlv.Breakpoint {
	bp.Disabled, bp.Cond = disabled, cond
	return bp
}

func (r *Recorder) addStop(req *Request, g int64, th *dlv.Thread, depth int) {
	fn := th.FuncName()
	if strings.HasPrefix(th.File, "<") || strings.HasSuffix(fn, "-fm") {
		return // compiler-made wrappers have no source
	}
	if n := len(req.Stops); n > 0 {
		last := req.Stops[n-1]
		if last.Func == fn && last.File == th.File && last.Line == th.Line {
			return // same line again (a breakpoint on top of a step)
		}
	}
	s := Stop{N: len(req.Stops), Func: fn, File: th.File, Line: th.Line, Depth: depth}
	scope := dlv.Scope{GoroutineID: g}
	method := !strings.Contains(fn, ".func") && (strings.Contains(fn, ").") || strings.Count(shortFunc(fn), ".") >= 2)
	args, _ := r.c.Args(scope, loadConfig)
	for i, v := range args {
		if len(s.Vars) >= maxVars {
			break
		}
		if strings.HasPrefix(v.Name, "~") {
			continue // unnamed results
		}
		receiver := method && i == 0
		s.Vars = append(s.Vars, r.renderVar(scope, v, true, receiver))
	}
	// On the first line of a call the frame isn't set up yet, so locals and
	// a closure's captured values read as junk: keep only the arguments.
	entering := true
	if n := len(req.Stops); n > 0 {
		last := req.Stops[n-1]
		entering = last.Depth < depth || (last.Depth == depth && last.Func != fn)
	}
	var locals []dlv.Variable
	if !entering {
		locals, _ = r.c.Locals(scope, loadConfig)
	}
	for _, v := range locals {
		if len(s.Vars) >= maxVars {
			break
		}
		s.Vars = append(s.Vars, r.renderVar(scope, v, false, false))
	}
	req.Stops = append(req.Stops, s)
}

// renderVar renders a value, following a pointer one level when it points
// at the module's own type and isn't the method's receiver.
func (r *Recorder) renderVar(scope dlv.Scope, v dlv.Variable, arg, receiver bool) Var {
	if v.Kind == dlv.KindPointer && !receiver && v.Base != 0 && strings.Contains(v.Type, r.opts.Module+"/") && !SecretName(v.Name) {
		if pv, err := r.c.Eval(scope, "*"+v.Name, loadConfig); err == nil && pv.Unreadable == "" {
			pv.Name, pv.Type = v.Name, v.Type
			out := r.render.Var(*pv, arg)
			out.Value = "&" + out.Value
			return out
		}
	}
	return r.render.Var(v, arg)
}

func normalizeDepth(stops []Stop) {
	if len(stops) == 0 {
		return
	}
	min := stops[0].Depth
	for _, s := range stops {
		if s.Depth < min {
			min = s.Depth
		}
	}
	for i := range stops {
		stops[i].Depth -= min
	}
}

// Stop ends the recording, takes the breakpoints out, lets the service run
// on and returns what was recorded. Module-relative names and the source
// lines are filled in here.
func (r *Recorder) Stop() (*Replay, error) {
	r.stop.Store(true)
	// Halt waits for Delve's answer; a Delve that never answers is handled
	// by the timeout below, so don't wait for it here.
	go func() { _, _ = r.c.Halt() }()
	select {
	case <-r.done:
		r.release()
	case <-time.After(r.opts.MaxDuration + 10*time.Second):
		// Delve is stuck on a command and holds its lock, so any call made
		// now would hang the run too. Close the connection, which ends the
		// stuck call, and wait for the loop so nothing writes r.out after.
		_ = r.c.Close()
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
		}
		r.out.Note = strings.TrimSpace(r.out.Note + " recording did not stop cleanly; the service may still be paused under Delve and its breakpoints are cleared on the next --replay run")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finish()
	if r.loopErr != nil && !r.errAfterStop {
		return r.out, r.loopErr
	}
	return r.out, nil
}

// release clears our breakpoints, sets the service running again and closes
// the connection without Detach, which would end the Delve server.
func (r *Recorder) release() {
	if bps, err := r.c.ListBreakpoints(); err == nil {
		for _, bp := range bps {
			if strings.HasPrefix(bp.Name, namePrefix) {
				_ = r.c.ClearBreakpoint(bp.ID)
			}
		}
	}
	if st, err := r.c.State(); err == nil && !st.Running && !st.Exited {
		go func() { _, _ = r.c.Continue() }()
		for i := 0; i < 20; i++ {
			time.Sleep(25 * time.Millisecond)
			if s, err := r.c.State(); err != nil || s.Running {
				break
			}
		}
	}
	_ = r.c.Close()
}

// finish makes names module-relative and keeps the source lines near each
// stop. Lines further than sourceContext from every stop are left empty.
func (r *Recorder) finish() {
	root := r.moduleRoot()
	r.out.Root = root
	near := map[string]map[int]bool{} // rel file -> lines to keep
	abs := map[string]string{}
	for i := range r.out.Requests {
		req := &r.out.Requests[i]
		for j := range req.Stops {
			s := &req.Stops[j]
			s.Func = strings.TrimPrefix(s.Func, r.opts.Module+"/")
			rel := relFile(s.File, root)
			abs[rel] = s.File
			s.File = rel
			if near[rel] == nil {
				near[rel] = map[int]bool{}
			}
			for l := s.Line - sourceContext; l <= s.Line+sourceContext; l++ {
				if l >= 1 {
					near[rel][l] = true
				}
			}
		}
	}
	r.out.Sources = map[string]*Source{}
	files := make([]string, 0, len(near))
	for f := range near {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, rel := range files {
		b, err := os.ReadFile(abs[rel])
		if err != nil && r.opts.SourceDir != "" {
			b, err = os.ReadFile(filepath.Join(r.opts.SourceDir, filepath.FromSlash(rel)))
		}
		if err != nil {
			continue
		}
		if src := window(strings.Split(string(b), "\n"), near[rel], r.opts.Mask); src != nil {
			r.out.Sources[rel] = src
		}
	}
	if len(r.out.Sources) == 0 {
		r.out.Sources = nil
	}
}

// window keeps the wanted lines of a file, masked, from the first wanted to
// the last; lines between that aren't wanted are empty strings.
func window(all []string, want map[int]bool, m *run.Masker) *Source {
	lo, hi := 0, 0
	for l := range want {
		if l > len(all) {
			continue
		}
		if lo == 0 || l < lo {
			lo = l
		}
		if l > hi {
			hi = l
		}
	}
	if lo == 0 {
		return nil
	}
	src := &Source{First: lo, Lines: make([]string, 0, hi-lo+1)}
	for l := lo; l <= hi; l++ {
		line := ""
		if want[l] {
			line = maskSource(m, all[l-1])
		}
		src.Lines = append(src.Lines, line)
	}
	return src
}

// moduleRoot works out where the module's files are from any stop in a
// package below the module root: its file's folder ends in the package path.
func (r *Recorder) moduleRoot() string {
	for _, req := range r.out.Requests {
		for _, s := range req.Stops {
			if !strings.HasPrefix(s.Func, r.opts.Module+"/") {
				continue
			}
			pkg := strings.TrimPrefix(s.Func, r.opts.Module+"/")
			if i := strings.Index(pkg, "."); i >= 0 {
				pkg = pkg[:i]
			}
			dir := filepath.ToSlash(filepath.Dir(s.File))
			if strings.HasSuffix(dir, "/"+pkg) {
				return strings.TrimSuffix(dir, "/"+pkg)
			}
		}
	}
	// Only package main ran: look for the module's go.mod above its files.
	for _, req := range r.out.Requests {
		for _, s := range req.Stops {
			for dir := filepath.Dir(s.File); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
				b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
				if err != nil {
					continue
				}
				if goModModule(b) == r.opts.Module {
					return filepath.ToSlash(dir)
				}
				return ""
			}
		}
	}
	return ""
}

func goModModule(b []byte) string {
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`)
		}
	}
	return ""
}

func relFile(file, root string) string {
	f := filepath.ToSlash(file)
	if root != "" && strings.HasPrefix(f, root+"/") {
		return strings.TrimPrefix(f, root+"/")
	}
	return filepath.Base(f)
}

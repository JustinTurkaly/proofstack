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

	entry   dlv.Breakpoint
	modBPs  []dlv.Breakpoint
	stop    atomic.Bool
	done    chan struct{}
	mu      sync.Mutex
	out     *Replay
	loopErr error
}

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
	c, err := dlv.Dial(opts.Addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("could not reach Delve at %s: %w", opts.Addr, err)
	}
	r := &Recorder{opts: opts, c: c, render: Renderer{Mask: opts.Mask}, done: make(chan struct{}),
		out: &Replay{Schema: Schema, Service: opts.Service, Module: opts.Module, Requests: []Request{}}}
	if err := r.setup(); err != nil {
		r.release()
		return nil, err
	}
	go r.loop()
	return r, nil
}

func (r *Recorder) setup() error {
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
	if err != nil {
		return fmt.Errorf("could not break on %s (is this a net/http server?): %w", entryFunc, err)
	}
	r.entry = *entry
	funcs, err := r.c.ListFunctions("^(" + regexp.QuoteMeta(r.opts.Module) + `/|main\.)`)
	if err != nil {
		return err
	}
	for i, f := range funcs {
		if skipFunc(f) {
			continue
		}
		bp, err := r.c.CreateBreakpoint(dlv.Breakpoint{Name: fmt.Sprintf("%sf%d", namePrefix, i), FunctionName: f, Disabled: true})
		if err != nil {
			continue // no code for it in this build
		}
		r.modBPs = append(r.modBPs, *bp)
	}
	if len(r.modBPs) == 0 {
		return fmt.Errorf("found no functions of module %s in the service; check --replay-module and that it was built with -gcflags=all=\"-N -l\"", r.opts.Module)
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
			r.loopErr = err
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
		if th == nil || th.Breakpoint == nil || th.Breakpoint.ID != r.entry.ID {
			continue
		}
		r.request(th.GoroutineID)
	}
}

// request follows one request on goroutine g from ServeHTTP to its return.
func (r *Recorder) request(g int64) {
	scope := dlv.Scope{GoroutineID: g}
	field := func(expr string) string {
		v, err := r.c.Eval(scope, expr, loadConfig)
		if err != nil || v.Unreadable != "" {
			return ""
		}
		return v.Value
	}
	method, path := field("req.Method"), field("req.URL.Path")
	for _, p := range r.opts.SkipPaths {
		if path == p {
			return
		}
	}
	r.mu.Lock()
	n := len(r.out.Requests)
	r.mu.Unlock()
	if n >= r.opts.MaxRequests {
		r.out.Note = fmt.Sprintf("stopped recording after %d requests", r.opts.MaxRequests)
		_ = r.c.AmendBreakpoint(withState(r.entry, true, ""))
		return
	}
	req := Request{Seq: n + 1, Method: method, Path: path, StartedAt: time.Now().UTC(), Stops: []Stop{},
		StepHeader: field(`req.Header["Proofstack-Step"][0]`)}
	frames, err := r.c.Stacktrace(g, 64)
	if err != nil {
		return
	}
	base := len(frames)
	r.arm(g)
	defer r.disarm()

	start := time.Now()
	deadline := start.Add(r.opts.MaxDuration)
	st, err := r.c.StepOut()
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
	normalizeDepth(req.Stops)
	r.mu.Lock()
	r.out.Requests = append(r.out.Requests, req)
	r.mu.Unlock()
}

// arm follows goroutine g: module breakpoints on for g only, entry off.
func (r *Recorder) arm(g int64) {
	cond := fmt.Sprintf("runtime.curg.goid == %d", g)
	_ = r.c.AmendBreakpoint(withState(r.entry, true, ""))
	for _, bp := range r.modBPs {
		if err := r.c.AmendBreakpoint(withState(bp, false, cond)); err != nil {
			fmt.Fprintf(r.opts.Log, "replay: could not arm %s: %v\n", bp.FunctionName, err)
		}
	}
}

// disarm goes back to waiting: module breakpoints off, entry on.
func (r *Recorder) disarm() {
	for _, bp := range r.modBPs {
		_ = r.c.AmendBreakpoint(withState(bp, true, ""))
	}
	_ = r.c.AmendBreakpoint(withState(r.entry, false, ""))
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
	_, _ = r.c.Halt()
	select {
	case <-r.done:
	case <-time.After(r.opts.MaxDuration + 10*time.Second):
		r.out.Note = strings.TrimSpace(r.out.Note + " recording did not stop cleanly")
	}
	r.release()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finish()
	if r.loopErr != nil && !r.stop.Load() {
		return r.out, r.loopErr
	}
	if r.loopErr != nil && r.out.Note == "" && !strings.Contains(r.loopErr.Error(), "connection") {
		r.out.Note = r.loopErr.Error()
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

// finish makes names module-relative and keeps the source around each stop.
func (r *Recorder) finish() {
	root := r.moduleRoot()
	lines := map[string][2]int{} // rel file -> first, last line wanted
	abs := map[string]string{}
	for i := range r.out.Requests {
		req := &r.out.Requests[i]
		for j := range req.Stops {
			s := &req.Stops[j]
			s.Func = strings.TrimPrefix(s.Func, r.opts.Module+"/")
			rel := relFile(s.File, root)
			abs[rel] = s.File
			s.File = rel
			w, ok := lines[rel]
			lo, hi := s.Line-sourceContext, s.Line+sourceContext
			if lo < 1 {
				lo = 1
			}
			if !ok || lo < w[0] {
				w[0] = lo
			}
			if hi > w[1] {
				w[1] = hi
			}
			lines[rel] = w
		}
	}
	r.out.Sources = map[string]*Source{}
	files := make([]string, 0, len(lines))
	for f := range lines {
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
		all := strings.Split(string(b), "\n")
		w := lines[rel]
		if w[1] > len(all) {
			w[1] = len(all)
		}
		if w[0] > w[1] {
			continue
		}
		src := &Source{First: w[0], Lines: make([]string, 0, w[1]-w[0]+1)}
		for _, l := range all[w[0]-1 : w[1]] {
			if r.opts.Mask != nil {
				l = r.opts.Mask.Exact(l)
			}
			src.Lines = append(src.Lines, l)
		}
		r.out.Sources[rel] = src
	}
	if len(r.out.Sources) == 0 {
		r.out.Sources = nil
	}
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

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	neturl "net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/compose"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/stub"
)

// envFlags are --profile and --requires, which choose the environment.
type envFlags struct{ profile, requires *string }

func addEnvFlags(fs *flag.FlagSet) *envFlags {
	return &envFlags{
		profile:  fs.String("profile", "", "start a profile from the stack file instead of every part"),
		requires: fs.String("requires", "", "start what a plan's requires block asks for (a YAML or JSON file)"),
	}
}

// resolve works out the environment the flags ask for: every part when
// neither is given.
func (e *envFlags) resolve(f *stackfile.File) (*stackfile.Environment, error) {
	switch {
	case *e.profile != "" && *e.requires != "":
		return nil, badInput("pass one of them; a requires block can name a profile with profile:", "--profile and --requires both given")
	case *e.profile != "":
		return f.Profile(*e.profile)
	case *e.requires != "":
		r, err := stackfile.RequiresFile(*e.requires)
		if err != nil {
			return nil, &cliError{Code: exitBadInput, Message: err.Error(),
				Fix: "a requires block has under_test (service names or all) and optional modes, dataset and surfaces; envstack schema stack shows it under $defs.requires"}
		}
		return f.Resolve(r, "requires "+*e.requires)
	}
	return f.Everything(), nil
}

const envFile = "profile.json"

func saveEnv(inst *instance.Instance, e *stackfile.Environment) error {
	b, err := jsonBytes(e)
	if err != nil {
		return err
	}
	return inst.WriteFile(envFile, b, 0o644)
}

// loadEnv reads the environment the instance was started in; an instance
// from before profiles ran every part.
func loadEnv(inst *instance.Instance, f *stackfile.File) (*stackfile.Environment, error) {
	b, err := os.ReadFile(filepath.Join(inst.Path(), envFile))
	if errors.Is(err, os.ErrNotExist) {
		return f.Everything(), nil
	}
	if err != nil {
		return nil, err
	}
	var e stackfile.Environment
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, fmt.Errorf("%s: %w", envFile, err)
	}
	if why := e.Stale(f); why != "" {
		return nil, badInput("run envstack up again to start the instance from the stack file as it is now",
			"the stack file changed since this instance started: %s", why)
	}
	return &e, nil
}

// mocks lists the WireMock services a plan needs, and reports a mock
// whose folder is missing as failed.
func (s *starter) mocks(p *stackfile.Plan) []compose.Mock {
	var out []compose.Mock
	add := func(name, dir string, port int, svc bool) {
		abs := filepath.Join(s.f.Dir, dir)
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			part := &health.Part{Name: name, Mode: stackfile.Mock, State: health.Failed, Check: "mappings folder exists",
				Expected: dir, Actual: "not there",
				Fix: "create " + dir + " with a mappings/ folder of WireMock stubs, or run " + name + " in another mode"}
			s.addPart(name, svc, part)
			return
		}
		_, err := os.Stat(filepath.Join(abs, "mappings"))
		out = append(out, compose.Mock{Service: stackfile.MockService(name), Image: stackfile.WireMockImage, Dir: abs, Port: port, Root: err == nil})
		if s.state.Mocks == nil {
			s.state.Mocks = map[string]string{}
		}
		s.state.Mocks[stackfile.MockService(name)] = name
	}
	for _, d := range p.Dependencies {
		if d.Mode == stackfile.Mock {
			add(d.Name, d.Mock, d.Port, false)
		}
	}
	for _, sv := range p.Services {
		if sv.Mode == stackfile.Mock {
			add(sv.Name, sv.Mock, sv.Port, true)
		}
	}
	return out
}

// addPart files a mock's or stub's part with the dependencies or, for a
// service, keeps it for when the services are reported.
func (s *starter) addPart(name string, svc bool, p *health.Part) {
	if !svc {
		s.report.Dependencies = append(s.report.Dependencies, p)
		return
	}
	if s.early == nil {
		s.early = map[string]*health.Part{}
	}
	s.early[name] = p
}

// servicePart is the report's part for a service: one filed early for a
// mock or stub, or a new one not started yet.
func (s *starter) servicePart(sv *stackfile.PlannedService, url string) *health.Part {
	if p := s.early[sv.Name]; p != nil {
		return p
	}
	p := &health.Part{Name: sv.Name, Mode: sv.Mode, State: health.NotStarted, URL: url}
	if sv.Mode == stackfile.Stub && sv.Stub == "set" {
		p.State, p.URL = health.Stubbed, ""
	}
	return p
}

// checkMock waits for a WireMock to answer its health endpoint.
func (s *starter) checkMock(ctx context.Context, name, url string, svc bool, wait time.Duration) *health.Part {
	p := &health.Part{Name: name, Mode: stackfile.Mock, URL: url}
	// The part's url may carry a path from the stack file; WireMock's
	// admin API sits at the root.
	admin := url
	if u, err := neturl.Parse(url); err == nil && u.Host != "" {
		admin = "http://" + u.Host
	}
	probe := health.Probe{HTTP: admin + "/__admin/health", Interval: 300 * time.Millisecond, Timeout: wait}
	r := health.Wait(ctx, probe, nil)
	if r.Ready {
		p.State, p.ReadyMS = health.Healthy, health.MS(r.Took)
	} else {
		p.State, p.Check, p.Expected, p.Actual = health.Failed, probe.Describe(), probe.Expected(), r.Actual
		p.Fix = "WireMock for " + name + " didn't answer; envstack logs " + name + " shows its log, and a mapping file that isn't valid JSON stops it"
		if lines, err := s.project.Logs(ctx, stackfile.MockService(name), logLines); err == nil {
			p.LogTail = lines
		}
	}
	return p
}

// stubService is the host process that serves a stub.
func (s *starter) stubService(name, serve string, port int) (*stackfile.PlannedService, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	logRel := s.inst.Rel("logs", name+".stub.jsonl")
	// Hits from an earlier up don't belong to this one.
	_ = os.Remove(filepath.Join(s.f.Dir, logRel))
	if s.state.Stubs == nil {
		s.state.Stubs = map[string]string{}
	}
	s.state.Stubs[name] = logRel
	return stubPlanned(name, serve, port, []string{exe, "__stub", "--serve", serve, "--addr", fmt.Sprintf("%s:%d", stackfile.DefaultHost, port), "--name", name, "--log", logRel}), nil
}

// stubPlanned is a stub listener as a service, checked by its port.
func stubPlanned(name, serve string, port int, command []string) *stackfile.PlannedService {
	scheme := "http"
	if serve == "tcp" {
		scheme = "tcp"
	}
	return &stackfile.PlannedService{Name: name, Mode: stackfile.Stub, Stub: serve, Dir: ".", Port: port,
		URL: fmt.Sprintf("%s://%s:%d", scheme, stackfile.DefaultHost, port), Command: command,
		Ready: stackfile.Check{TCP: true, Interval: "100ms", Timeout: "10s"}}
}

// serviceCheck checks a service that is up as its mode runs it.
func (s *starter) serviceCheck(ctx context.Context, sv, shown *stackfile.PlannedService) *health.Part {
	switch {
	case sv.Mode == stackfile.Mock:
		return s.checkMock(ctx, sv.Name, shown.URL, true, recheckTimeout)
	case sv.Mode == stackfile.Stub && sv.Stub == "set":
		return &health.Part{Name: sv.Name, Mode: sv.Mode, State: health.Stubbed}
	case sv.Mode == stackfile.Stub:
		st := stubPlanned(sv.Name, sv.Stub, sv.Port, nil)
		return s.serviceNow(ctx, st, st)
	}
	return s.serviceNow(ctx, sv, shown)
}

// stubWarnings adds a warning for every stub a caller sent data to.
func (s *starter) stubWarnings() {
	if s.state == nil {
		return
	}
	byPid := map[int]string{}
	for _, sv := range s.state.Services {
		byPid[sv.Pid] = sv.Name
	}
	for _, name := range sortedKeys(s.state.Stubs) {
		hits, err := stub.Read(filepath.Join(s.f.Dir, s.state.Stubs[name]))
		if err != nil || len(hits) == 0 {
			continue
		}
		who := stub.Callers(hits, func(pid int) string { return byPid[pid] })
		s.warn(name, fmt.Sprintf("%s runs as a stub, and something used it: %s sent it data (%s)", name, strings.Join(who, ", "), s.state.Stubs[name]),
			"a stub is a promise the test doesn't use it; run "+name+" real or as a mock (modes: { "+name+": real }), or find why the caller sends to it")
	}
}

// stubCmd is the hidden envstack __stub, the listener a stub runs.
func (a *app) stubCmd(args []string) error {
	fs := newFlags("__stub")
	serve := fs.String("serve", "tcp", "tcp or http")
	addr := fs.String("addr", "127.0.0.1:0", "where to listen")
	name := fs.String("name", "stub", "the part this stands in for")
	logPath := fs.String("log", "stub.jsonl", "where to log what callers send")
	if _, err := a.flags(fs, args); err != nil {
		return err
	}
	ctx, stop := signalContext()
	defer stop()
	return stub.Serve(ctx, *serve, *addr, *name, *logPath)
}

// plan prints the environment a profile or requires block resolves to,
// starting nothing.
func (a *app) planCmd(args []string) error {
	fs := newFlags("plan")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	ef := addEnvFlags(fs)
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("plan takes flags only; run envstack plan -h", "plan doesn't take %q", pos[0])
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	e, err := ef.resolve(f)
	if err != nil {
		return err
	}
	// Warnings only a full plan finds, such as a config key the
	// committed file doesn't have, belong here too.
	p, err := f.Plan(stackfile.PlanOptions{Instance: "main", FreePort: freePorts(f, nil, nil), Env: e})
	if err != nil {
		return err
	}
	e.Warnings = p.Warnings[len(f.Warnings):]
	for _, w := range e.Warnings {
		fmt.Fprintf(a.log, "envstack: warning: %s\n", w)
	}
	return a.result(e, func(w io.Writer) { printEnv(w, f, e) })
}

// profiles lists the stack file's profiles and what each starts.
func (a *app) profilesCmd(args []string) error {
	fs := newFlags("profiles")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("profiles takes flags only", "profiles doesn't take %q", pos[0])
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	type entry struct {
		Name string `json:"name"`
		*stackfile.Environment
	}
	doc := struct {
		Stack    string  `json:"stack"`
		Profiles []entry `json:"profiles"`
	}{Stack: f.Name, Profiles: []entry{}}
	for _, n := range sortedKeys(f.Profiles) {
		e, err := f.Profile(n)
		if err != nil {
			return err
		}
		doc.Profiles = append(doc.Profiles, entry{n, e})
	}
	return a.result(doc, func(w io.Writer) {
		if len(doc.Profiles) == 0 {
			fmt.Fprintf(w, "%s has no profiles. Add them under profiles: in the stack file; envstack up starts every part.\n", f.Name)
			return
		}
		for _, p := range doc.Profiles {
			var parts []string
			for _, c := range p.Parts {
				parts = append(parts, c.Name+" "+c.Mode)
			}
			fmt.Fprintf(w, "%-24s %s\n", p.Name, strings.Join(parts, ", "))
		}
	})
}

func printEnv(w io.Writer, f *stackfile.File, e *stackfile.Environment) {
	fmt.Fprintf(w, "Environment for %s from %s. Nothing was started.\n\n", f.Name, e.Source)
	for _, c := range e.Parts {
		mode := c.Mode
		if c.Stub != "" {
			mode += " (" + c.Stub + ")"
		}
		fmt.Fprintf(w, "  %-16s %-11s %-12s %s\n", c.Name, c.Kind, mode, c.Reason)
	}
	if len(e.NotNeeded) > 0 {
		fmt.Fprintf(w, "\nNot started: %s\n", strings.Join(e.NotNeeded, ", "))
	}
	if len(e.Surfaces) > 0 {
		fmt.Fprintf(w, "Surfaces checked: %s\n", strings.Join(e.Surfaces, ", "))
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// startMocks starts the WireMock services and waits for each to answer.
func (s *starter) startMocks(ctx context.Context, p *stackfile.Plan, mocks []compose.Mock) bool {
	names := make([]string, len(mocks))
	for i, m := range mocks {
		names[i] = m.Service
	}
	t := time.Now()
	upErr := s.project.Up(ctx, names, s.wait)
	ok := true
	check := func(name, url string, svc bool) {
		var part *health.Part
		if upErr != nil {
			part = &health.Part{Name: name, Mode: stackfile.Mock, URL: url, State: health.Failed, Check: "compose up",
				Expected: "WireMock running", Actual: upErr.Error(),
				Fix: "Compose couldn't start the WireMock for " + name + "; the image is " + stackfile.WireMockImage + ", which must be pullable"}
		} else {
			left := s.wait - time.Since(t)
			if left < 10*time.Second {
				left = 10 * time.Second
			}
			part = s.checkMock(ctx, name, url, svc, left)
		}
		if part.State != health.Healthy {
			ok = false
		}
		s.addPart(name, svc, part)
	}
	for _, d := range p.Dependencies {
		if d.Mode == stackfile.Mock && s.state.Mocks[stackfile.MockService(d.Name)] != "" {
			check(d.Name, d.URL, false)
		}
	}
	for _, sv := range p.Services {
		if sv.Mode == stackfile.Mock && s.state.Mocks[stackfile.MockService(sv.Name)] != "" {
			check(sv.Name, sv.URL, true)
		}
	}
	return ok
}

// startStubDeps starts the listeners of stubbed dependencies that serve.
func (s *starter) startStubDeps(ctx context.Context, p *stackfile.Plan) bool {
	for _, d := range p.Dependencies {
		if d.Mode != stackfile.Stub || d.Stub == "set" {
			continue
		}
		part := &health.Part{Name: d.Name, Mode: stackfile.Stub, State: health.NotStarted}
		s.report.Dependencies = append(s.report.Dependencies, part)
		st, err := s.stubService(d.Name, d.Stub, d.Port)
		if err != nil {
			part.State, part.Actual = health.Failed, err.Error()
			return false
		}
		part.URL = st.URL
		if !s.run(ctx, st, st, part) {
			return false
		}
	}
	return true
}

// stopUnneeded stops the Compose services an earlier up started that this
// environment no longer needs; the rest keep running.
func (s *starter) stopUnneeded(ctx context.Context, old *instance.State, now []string) {
	before := old.Deps
	keep := map[string]bool{}
	for _, n := range now {
		keep[n] = true
	}
	var stop []string
	for _, n := range before {
		if !keep[n] {
			stop = append(stop, n)
		}
	}
	if len(stop) == 0 {
		return
	}
	// The old override file still names the mocks it started.
	p := *s.project
	p.Override = old.Override
	if err := p.Stop(ctx, stop); err != nil {
		s.warn("", "couldn't stop "+strings.Join(stop, ", ")+", which this environment doesn't need: "+err.Error(), "envstack down stops everything")
		return
	}
	s.a.progress("stopped %s: not needed by %s", strings.Join(stop, ", "), s.env.Source)
}

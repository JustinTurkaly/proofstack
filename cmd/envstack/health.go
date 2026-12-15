package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/compose"
	"github.com/JustinTurkaly/proofstack/envstack/docker"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/proc"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// recheckTimeout caps how long health waits on one service's ready check:
// the service is already up, so a check that fails for this long fails.
const recheckTimeout = 5 * time.Second

// checked is an instance that is up, with its plan resolved again from
// the ports up picked.
type checked struct {
	s           *starter
	real, shown *stackfile.Plan
	unlock      func()
}

// attach loads an instance that is up, locks it and checks its
// dependencies, ready to check or restart its services.
func (a *app) attach(ctx context.Context, cmd string, args []string) (*checked, []string, error) {
	fs := newFlags(cmd)
	file := fs.String("file", defaultFile(), "the stack file")
	name := fs.String("instance", defaultInstance(), "the instance")
	pos, err := a.flags(fs, args)
	if err != nil {
		return nil, nil, err
	}
	t, err := a.target(*file, *name, true)
	if err != nil {
		return nil, nil, err
	}
	*name = t.inst.Name
	if t.state == nil {
		return nil, nil, &cliError{Code: exitUnhealthy, Message: "instance " + *name + " isn't up",
			Fix: "run envstack up --instance " + *name}
	}
	unlock, err := t.inst.Lock(lockWait, lockHolder())
	if err != nil {
		return nil, nil, lockError(err)
	}
	env, err := loadEnv(t.inst, t.f)
	if err != nil {
		unlock()
		return nil, nil, err
	}
	s := &starter{a: a, f: t.f, inst: t.inst, state: t.state, start: time.Now(), report: newReport(t.f, *name), cmd: cmd, env: env}
	s.report.Environment = env.Source
	s.project = t.project()
	c := &checked{s: s, unlock: unlock}

	// The dependencies, as Compose sees them now.
	tDeps := time.Now()
	var ps map[string]*compose.Container
	noDocker := "" // why Compose couldn't be asked, if it couldn't
	if len(t.state.Deps) > 0 && s.project != nil {
		if !docker.Answers(ctx) {
			noDocker = "the Docker daemon isn't answering"
		} else if ps, err = s.project.Ps(ctx); err != nil {
			noDocker = "docker compose ps failed: " + err.Error()
		}
	}
	for _, n := range t.state.Deps {
		if t.state.Mocks[n] != "" {
			continue // checked once the plan gives its address
		}
		if noDocker != "" {
			s.report.Dependencies = append(s.report.Dependencies, &health.Part{Name: n, Mode: "real", State: health.Failed,
				Check: "Docker answers", Expected: "Docker answers", Actual: noDocker,
				Fix: "start Docker, then run envstack health again; envstack up --instance " + *name + " starts Docker when it can"})
			continue
		}
		s.report.Dependencies = append(s.report.Dependencies, s.depNow(ctx, n, ps[n]))
	}
	for _, n := range t.state.Native {
		s.report.Dependencies = append(s.report.Dependencies, s.nativeNow(ctx, n))
	}
	if t.state.Driver != "" {
		s.report.Driver = &health.Driver{Name: t.state.Driver, Reason: t.state.DriverReason}
	}
	s.times.DependenciesMS = time.Since(tDeps).Milliseconds()

	// The ports up picked, so every address comes out as up resolved it.
	// An instance from an envstack older than health has none saved.
	ports := &portMemo{given: t.state.Ports, pick: func() (int, error) {
		return 0, errors.New("the stack file asks for more ports than up picked")
	}}
	unfixed := false
	for _, sv := range t.f.Services {
		unfixed = unfixed || sv.Port == 0
	}
	if len(t.state.Ports) == 0 && len(t.state.Services) > 0 && unfixed {
		ports.pick = freePorts(t.f, nil, nil)
		s.warn("", "instance "+*name+" was started by an older envstack that didn't save its ports, so services may be checked on the wrong port",
			"run envstack up --instance "+*name+" once to save them")
	}
	published := func(dep string, container int) (int, bool) {
		if x := ps[dep]; x != nil {
			h, ok := x.Ports[container]
			return h, ok
		}
		return 0, false
	}
	if t.state.Driver == driverNative {
		published = nativePublished(t.state)
	}
	opts := stackfile.PlanOptions{Instance: *name, FreePort: ports.next, PublishedPort: published, Reveal: true, Env: env, AutoPorts: t.state.AutoPorts}
	if c.real, err = t.f.Plan(opts); err == nil {
		ports.replay()
		opts.Reveal = false
		c.shown, err = t.f.Plan(opts)
	}
	if err != nil && noDocker != "" {
		unlock()
		return nil, nil, &cliError{Code: exitUnhealthy, Message: "instance " + *name + " can't be checked: " + noDocker,
			Fix: "start Docker, then run envstack " + cmd + " again"}
	}
	if err != nil {
		unlock()
		return nil, nil, &cliError{Code: exitBadInput, Message: "the stack file no longer matches instance " + *name + ": " + err.Error(),
			Fix: "run envstack up --instance " + *name + " to start it from the stack file as it is now"}
	}
	for _, p := range s.report.Dependencies {
		for _, d := range c.shown.Dependencies {
			if d.Name == p.Name {
				p.Mode, p.URL = d.Mode, d.URL
			}
		}
	}
	// Mocks and stubs, which up started outside the compose file.
	for _, d := range c.shown.Dependencies {
		switch {
		case d.Mode == stackfile.Mock:
			s.addPart(d.Name, false, s.checkMock(ctx, d.Name, d.URL, false, recheckTimeout))
		case d.Mode == stackfile.Stub && d.Stub == "set":
			s.addPart(d.Name, false, &health.Part{Name: d.Name, Mode: d.Mode, State: health.Stubbed})
		case d.Mode == stackfile.Stub:
			st := stubPlanned(d.Name, d.Stub, d.Port, nil)
			s.addPart(d.Name, false, s.serviceNow(ctx, st, st))
		}
	}
	return c, pos, nil
}

// depNow reports one dependency's container as it is now.
func (s *starter) depNow(ctx context.Context, n string, c *compose.Container) *health.Part {
	p := &health.Part{Name: n, Mode: "real", State: health.Stopped}
	wantDone := s.f.Dependencies[n] != nil && s.f.Dependencies[n].Wait == "completed"
	switch {
	case c == nil:
		p.State, p.Check, p.Expected, p.Actual = health.Failed, "container exists", "running", "no container"
		p.Fix = n + " isn't running; envstack up --instance " + s.state.Instance + " starts it again"
		return p
	case wantDone && c.State == "exited" && c.ExitCode == 0:
		p.State, p.ExitCode = health.Completed, intp(0)
		return p
	case c.Health == "healthy":
		p.State = health.Healthy
		return p
	case c.Health == "" && c.State == "running":
		p.State = health.Running
		return p
	case c.State == "exited":
		p.State, p.ExitCode, p.Check = health.Failed, intp(c.ExitCode), "keeps running"
		p.Expected, p.Actual = "running", fmt.Sprintf("exited with code %d", c.ExitCode)
	default:
		p.State, p.Check = health.Failed, "Compose healthcheck"
		p.Expected, p.Actual = "healthy", c.State+" "+c.Health
	}
	if lines, err := s.project.Logs(ctx, n, logLines); err == nil {
		p.LogTail = lines
	}
	p.Fix = composeFix(n, "", s.project)
	return p
}

// serviceNow checks one running host service without restarting it.
func (s *starter) serviceNow(ctx context.Context, sv, shown *stackfile.PlannedService) *health.Part {
	p := &health.Part{Name: sv.Name, Mode: sv.Mode, URL: shown.URL, State: health.Stopped}
	st := s.state.Service(sv.Name)
	if st == nil {
		p.State, p.Fix = health.NotStarted, "envstack restart "+sv.Name+" --instance "+s.state.Instance+" starts it"
		return p
	}
	if !proc.Running(st.Pid, st.Ident) {
		p.State, p.Check, p.Expected, p.Actual = health.Failed, "process is running", "running", fmt.Sprintf("pid %d has stopped", st.Pid)
		p.LogTail = docker.Tail(filepath.Join(s.f.Dir, st.Log), logLines)
		p.Fix = sv.Name + " stopped; read its log tail, then envstack restart " + sv.Name + " --instance " + s.state.Instance + " builds and starts it again"
		return p
	}
	probe := probeFor(sv, filepath.Join(s.f.Dir, readyDir(sv)))
	if probe.Timeout > recheckTimeout {
		probe.Timeout = recheckTimeout
	}
	r := health.Wait(ctx, probe, nil)
	if r.Ready {
		p.State, p.ReadyMS = health.Healthy, health.MS(r.Took)
		return p
	}
	p.State, p.Check, p.Expected, p.Actual = health.Failed, probeFor(shown, "").Describe(), probe.Expected(), r.Actual
	p.LogTail = docker.Tail(filepath.Join(s.f.Dir, st.Log), logLines)
	p.Fix = fmt.Sprintf("%s is running but failed %s for %s; read its log tail, then envstack restart %s --instance %s", sv.Name, p.Check, probe.Timeout, sv.Name, s.state.Instance)
	return p
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// health checks every layer of an instance that is up, restarting
// nothing, and writes the report.
func (a *app) health(args []string) error {
	ctx, stop := signalContext()
	defer stop()
	c, pos, err := a.attach(ctx, "health", args)
	if err != nil {
		return err
	}
	defer c.unlock()
	if len(pos) > 0 {
		return badInput("health takes flags only; run envstack health -h", "health doesn't take %q", pos[0])
	}
	s := c.s
	// Nothing just started, so a surface that fails now is failing.
	s.surfaceWait = 3 * time.Second
	t := time.Now()
	for i, sv := range c.real.Services {
		s.report.Services = append(s.report.Services, s.serviceCheck(ctx, sv, c.shown.Services[i]))
	}
	s.times.ServicesMS = time.Since(t).Milliseconds()
	return s.finish(ctx, c.shown, c.real)
}

// restart builds one host service again, starts it, then checks it and
// every other part.
func (a *app) restart(args []string) error {
	ctx, stop := signalContext()
	defer stop()
	c, pos, err := a.attach(ctx, "restart", args)
	if err != nil {
		return err
	}
	defer c.unlock()
	if len(pos) != 1 {
		return badInput("name one service: envstack restart NAME; envstack status lists them", "restart takes one service name")
	}
	name, s := pos[0], c.s
	idx := -1
	for i, sv := range c.real.Services {
		if sv.Name == name {
			idx = i
		}
	}
	if idx < 0 {
		if s.f.Dependencies[name] != nil || s.f.ComposeServices[name] != nil {
			return badInput("restart works on the host services; for a Compose dependency run docker compose -p "+s.state.Project+" restart "+name,
				"%s is a dependency, not a service", name)
		}
		return badInput("envstack status lists the services", "no service named %q", name)
	}
	if m := c.real.Services[idx].Mode; m != stackfile.Real {
		return badInput("only a real service is built and started again; envstack up starts its "+m+" again",
			"%s runs as a %s here, so there is nothing to restart", name, m)
	}
	s.report.Restarted = name
	if !s.depsOK() {
		// The old process keeps running: a new one couldn't reach what
		// it needs either.
		blocker := s.firstFailed()
		for i, sv := range c.real.Services {
			p := &health.Part{Name: sv.Name, Mode: sv.Mode, URL: c.shown.Services[i].URL, State: health.NotStarted, BlockedBy: blocker}
			if i != idx {
				p = s.serviceCheck(ctx, sv, c.shown.Services[i])
			}
			s.report.Services = append(s.report.Services, p)
		}
		s.warn(name, name+" wasn't restarted, because "+blocker+" isn't healthy", "fix "+blocker+" first; the report says how")
		return s.finish(ctx, c.shown, c.real)
	}
	t := time.Now()
	parts := map[string]*health.Part{}
	for i, sv := range c.real.Services {
		p := &health.Part{Name: sv.Name, Mode: sv.Mode, URL: c.shown.Services[i].URL, State: health.NotStarted}
		if i != idx {
			// The others are checked as they are, before this one stops.
			p = s.serviceCheck(ctx, sv, c.shown.Services[i])
		}
		parts[sv.Name] = p
		s.report.Services = append(s.report.Services, p)
	}
	sv, shown := c.real.Services[idx], c.shown.Services[idx]
	if old := s.state.Service(name); old != nil {
		if proc.Stop(old.Pid, old.Ident, 5*time.Second) {
			a.progress("stopped %s (pid %d)", name, old.Pid)
		}
		kept := s.state.Services[:0]
		for _, x := range s.state.Services {
			if x.Name != name {
				kept = append(kept, x)
			}
		}
		s.state.Services = kept
		if err := s.inst.SaveState(s.state); err != nil {
			return err
		}
	}
	one := &stackfile.Plan{Services: []*stackfile.PlannedService{sv}}
	if s.build(ctx, one, parts) {
		s.run(ctx, sv, shown, parts[name])
	}
	s.times.ServicesMS = time.Since(t).Milliseconds()
	return s.finish(ctx, c.shown, c.real)
}

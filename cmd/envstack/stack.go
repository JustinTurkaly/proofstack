package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/envstack/compose"
	"github.com/JustinTurkaly/proofstack/envstack/docker"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/points"
	"github.com/JustinTurkaly/proofstack/envstack/proc"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// logLines is how many log lines a failing part brings into the report.
const logLines = 40

// starter holds what one envstack up needs as it goes.
type starter struct {
	a       *app
	f       *stackfile.File
	inst    *instance.Instance
	state   *instance.State
	project *compose.Project
	report  *health.Report
	start   time.Time
	wait    time.Duration // how long Compose may take to make the dependencies ready
	times   health.Timings
	// surfaceWait is how long a failing surface check retries; 10s
	// when 0, right after services start.
	surfaceWait time.Duration
	tServices   time.Time // when up began building the services
	cmd         string    // the command, for messages: up, health or restart
	auto        bool      // up --ports auto
	driver      string    // up --driver: docker, native or auto
	old         *instance.State
	env         *stackfile.Environment
	// early holds the parts of mock and stub services, filed before the
	// services are reported.
	early map[string]*health.Part
	// warnMu guards report.Warnings: native dependencies are waited on
	// side by side.
	warnMu sync.Mutex
}

// progress notes a finished step on stderr. On a terminal it gets a check
// mark; otherwise it is one plain "envstack: ..." line, as always.
func (a *app) progress(format string, args ...any) {
	a.progressLive().Note(fmt.Sprintf(format, args...))
}

// waiting starts a spinner for something envstack waits on. Plain output
// is the same one line progress prints.
func (a *app) waiting(format string, args ...any) {
	a.progressLive().Wait(fmt.Sprintf(format, args...))
}

// ready ends the spinner as done, with msg in its place.
func (a *app) ready(format string, args ...any) {
	a.progressLive().Done(fmt.Sprintf(format, args...))
}

// failed ends the spinner, if any, with a cross.
func (a *app) failed() { a.progressLive().Stop(false) }

func (a *app) progressLive() *term.Live {
	if a.live == nil {
		a.live = term.NewLive(a.log, "envstack: ", !a.json)
	}
	return a.live
}

// startStack is envstack up without --dry-run.
func (a *app) startStack(f *stackfile.File, name string, wait time.Duration, env *stackfile.Environment, auto bool, driver string) error {
	if f.Generated() {
		// No compose file of its own: write Envstack's, then run it like
		// any other.
		_, err := f.WriteGenerated()
		var ee *stackfile.EditedError
		if errors.As(err, &ee) {
			return editedError(ee)
		}
		if err != nil {
			return err
		}
		if err := f.UseGenerated(); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := &starter{a: a, f: f, inst: instance.New(f.Dir, name), start: time.Now(), wait: wait, env: env, auto: auto, driver: driver}
	if err := s.inst.Prepare(); err != nil {
		return err
	}
	unlock, err := s.inst.Lock(lockWait, lockHolder())
	if err != nil {
		return lockError(err)
	}
	defer unlock()
	// Values from an earlier up must not outlive it: vars.env comes back
	// only when this up is healthy.
	if err := s.inst.Remove("vars.env"); err != nil {
		return err
	}

	s.report = newReport(f, name)
	s.report.Environment = env.Source
	var held []stackfile.Problem // shown once the driver is known
	for _, w := range f.Warnings {
		if nativeReady(f, w) {
			held = append(held, w)
			continue
		}
		s.warn(w.Path, w.Message, w.Fix)
	}
	for _, w := range env.Warnings {
		s.warn(w.Path, w.Message, w.Fix)
	}
	if err := saveEnv(s.inst, env); err != nil {
		return err
	}

	// An instance that is already up keeps its containers; its host
	// services are stopped and started again from fresh builds.
	old, err := s.inst.LoadState()
	if err != nil {
		return err
	}
	if old != nil {
		for _, svc := range old.Services {
			if proc.Stop(svc.Pid, svc.Ident, 5*time.Second) {
				a.progress("stopped %s (pid %d) from the last up, to start it again", svc.Name, svc.Pid)
			}
		}
	}

	s.old = old
	var prev, reserve []int
	if old != nil {
		prev = old.Ports // the same ports again while they're free
		if auto && old.AutoPorts {
			for _, m := range old.Published {
				for _, p := range m {
					reserve = append(reserve, p) // autoPorts asks Compose for these again
				}
			}
		}
	}
	ports := &portMemo{pick: freePorts(f, prev, reserve)}
	draft, err := f.Plan(stackfile.PlanOptions{Instance: name, FreePort: ports.next, Env: env, AutoPorts: auto})
	if err != nil {
		return err
	}
	// The plan's warnings start with the stack file's and the
	// environment's, given above; the rest are its own (stub keys,
	// config keys).
	for _, w := range draft.Warnings[len(f.Warnings)+len(env.Warnings):] {
		s.warn(w.Path, w.Message, w.Fix)
	}
	var deps []string // the real compose services up starts
	for _, d := range draft.Dependencies {
		if d.Mode == stackfile.Real {
			deps = append(deps, d.Name)
		} else if d.Mode == stackfile.Stub && d.Stub == "set" {
			s.report.Dependencies = append(s.report.Dependencies, &health.Part{Name: d.Name, Mode: d.Mode, State: health.Stubbed})
		}
	}
	s.state = &instance.State{Stack: f.Name, Instance: name, Project: draft.Project, Compose: f.Compose,
		Started: s.start.UTC(), Deps: deps, Services: []*instance.ServiceState{}, Ports: ports.given, AutoPorts: auto}
	mocks := s.mocks(draft)
	composeSvcs := append([]string{}, deps...)
	for _, m := range mocks {
		composeSvcs = append(composeSvcs, m.Service)
	}
	s.state.Deps = composeSvcs
	driverName, reason, err := s.pickDriver(ctx, s.driver, deps, len(mocks))
	if err != nil {
		return err
	}
	if driverName != "" {
		s.report.Driver = &health.Driver{Name: driverName, Reason: reason}
		s.state.Driver, s.state.DriverReason = driverName, reason
	}
	native := driverName == driverNative
	if !native {
		for _, w := range held {
			s.warn(w.Path, w.Message, w.Fix)
		}
	}
	// Native processes from the last up that are still running and still
	// needed stay recorded from the first save on, so down can stop them
	// even if this up fails or is killed before it gets to them.
	keep := map[string]bool{}
	if native && old != nil && old.Driver == driverNative {
		want := map[string]bool{}
		for _, n := range deps {
			if f.Dependencies[n].Wait != "completed" {
				want[n] = true
			}
		}
		for _, n := range old.Native {
			if want[n.Name] && proc.Running(n.Pid, n.Ident) {
				keep[n.Name] = true
				s.state.Native = append(s.state.Native, n)
			}
		}
	}
	if native {
		// Nothing of this instance runs in Compose.
		composeSvcs, s.state.Deps = nil, nil
		// A Compose project from an earlier docker up stays recorded, so a
		// later down removes its containers and volumes.
		s.state.Compose = nil
		if old != nil {
			s.state.Compose = old.Compose
		}
	}
	// Saved before anything starts, so down can clean up even if this up
	// is interrupted part way.
	if err := s.inst.SaveState(s.state); err != nil {
		return err
	}
	s.project = &compose.Project{Name: draft.Project, Dir: f.Dir, Files: f.Compose}
	if old != nil && (len(old.Deps) > 0 && (!native || docker.Answers(ctx))) {
		s.stopUnneeded(ctx, old, composeSvcs)
	}
	if old != nil && old.Driver == driverNative {
		if stopped := stopNative(old.Native, keep); len(stopped) > 0 {
			a.progress("stopped %s: not needed now", strings.Join(stopped, ", "))
		}
	}

	// Docker and the dependencies.
	if native {
		ok, err := s.runNative(ctx, deps, ports, old)
		if err != nil {
			return err
		}
		if !ok {
			blocker := s.firstFailed()
			for _, sv := range draft.Services {
				p := s.servicePart(sv, sv.URL)
				if p.State == health.NotStarted {
					p.BlockedBy = blocker
				}
				s.report.Services = append(s.report.Services, p)
			}
			return s.finish(ctx, draft, nil)
		}
	} else if len(composeSvcs) > 0 {
		info, err := docker.Ensure(ctx, docker.Options{LogDir: filepath.Join(f.Dir, instance.Root), Euid: os.Geteuid()})
		if err != nil {
			return dockerError(err)
		}
		s.report.Docker = &health.Docker{StartedByEnvstack: info.StartedByEnvstack, Version: info.Version}
		s.state.Docker = info.StartedByEnvstack
		if info.StartedByEnvstack {
			a.progress("the Docker daemon wasn't running; started dockerd (log: %s)", rel(f.Dir, info.Log))
		}
		if err := s.buildOverride(ctx, deps, mocks); err != nil {
			return err
		}
		if err := s.inst.SaveState(s.state); err != nil {
			return err
		}
		a.waiting("starting %s with Compose (project %s)", strings.Join(composeSvcs, ", "), draft.Project)
		ok := len(deps) == 0 || s.startDeps(ctx, deps)
		if ok && len(mocks) > 0 {
			ok = s.startMocks(ctx, draft, mocks)
		}
		if !ok {
			a.failed()
			blocker := s.firstFailed()
			for _, sv := range draft.Services {
				p := s.servicePart(sv, sv.URL)
				if p.State == health.NotStarted {
					p.BlockedBy = blocker
				}
				s.report.Services = append(s.report.Services, p)
			}
			return s.finish(ctx, draft, nil)
		}
	}

	// Every port is known now, so the real plan can resolve.
	var ps map[string]*compose.Container
	if !native {
		ps = s.ps(ctx, deps)
	}
	for _, n := range deps {
		if c := ps[n]; c != nil && len(c.Ports) > 0 {
			if s.state.Published == nil {
				s.state.Published = map[string]map[string]int{}
			}
			m := map[string]int{}
			for cp, hp := range c.Ports {
				m[strconv.Itoa(cp)] = hp
			}
			s.state.Published[n] = m
		}
	}
	published := func(dep string, container int) (int, bool) {
		if c := ps[dep]; c != nil {
			h, ok := c.Ports[container]
			return h, ok
		}
		return 0, false
	}
	if native {
		published = nativePublished(s.state)
	}
	ports.replay()
	real, err := f.Plan(stackfile.PlanOptions{Instance: name, FreePort: ports.next, PublishedPort: published, Reveal: true, Env: env, AutoPorts: auto})
	if err != nil {
		return err
	}
	ports.replay()
	shown, err := f.Plan(stackfile.PlanOptions{Instance: name, FreePort: ports.next, PublishedPort: published, Env: env, AutoPorts: auto})
	if err != nil {
		return err
	}
	s.state.Ports = ports.given
	if !s.startStubDeps(ctx, real) {
		for _, sv := range shown.Services {
			p := s.servicePart(sv, sv.URL)
			if p.State == health.NotStarted {
				p.BlockedBy = s.firstFailed()
			}
			s.report.Services = append(s.report.Services, p)
		}
		return s.finish(ctx, shown, nil)
	}
	for _, p := range s.report.Dependencies {
		for _, d := range shown.Dependencies {
			if d.Name == p.Name && d.URL != "" {
				p.URL = d.URL
			}
		}
	}
	return s.startServices(ctx, real, shown)
}

// startDeps runs compose up --wait and reports each dependency. It
// returns false when one isn't ready.
func (s *starter) startDeps(ctx context.Context, deps []string) bool {
	t := time.Now()
	var waitFor, oneShots []string
	for _, n := range deps {
		if d := s.f.Dependencies[n]; d != nil && d.Wait == "completed" {
			oneShots = append(oneShots, n)
		} else {
			waitFor = append(waitFor, n)
		}
	}
	upErr := s.project.Up(ctx, waitFor, s.wait)
	if upErr == nil && len(oneShots) > 0 {
		left := s.wait - time.Since(t)
		if left < 10*time.Second {
			left = 10 * time.Second
		}
		_, upErr = s.project.StartOneShots(ctx, oneShots, left)
	}
	took := time.Since(t)
	s.times.DependenciesMS = took.Milliseconds()
	ps, psErr := s.project.Ps(ctx)
	if psErr != nil && upErr == nil {
		upErr = psErr
	}
	ok := upErr == nil
	var first *health.Part
	for _, n := range deps {
		p := &health.Part{Name: n, Mode: "real"}
		c := ps[n]
		wantDone := s.f.Dependencies[n] != nil && s.f.Dependencies[n].Wait == "completed"
		switch {
		case c == nil:
			p.State = health.NotStarted
		case wantDone && c.State == "exited" && c.ExitCode == 0:
			p.State, p.ExitCode = health.Completed, intp(0)
		case wantDone && c.State == "exited":
			p.State, p.ExitCode, p.Check = health.Failed, intp(c.ExitCode), "exits 0"
			p.Expected, p.Actual = 0, c.ExitCode
		case wantDone:
			p.State, p.Check = health.Failed, "exits 0"
			p.Expected, p.Actual = "exited with code 0", "still "+c.State+" after "+s.wait.String()
		case c.Health == "healthy":
			p.State = health.Healthy
		case c.Health == "" && c.State == "running":
			p.State = health.Running
			where := "its entry under dependencies: in the stack file"
			if len(s.f.Compose) > 0 {
				where = strings.Join(s.f.Compose, ", ")
			}
			s.warn(n, n+" has no Compose healthcheck, so Envstack treats it as ready once its container runs; it may not take connections yet",
				"add a healthcheck to "+n+" in "+where+", like test: [CMD, pg_isready] for Postgres")
		case c.State == "exited":
			p.State, p.ExitCode, p.Check = health.Failed, intp(c.ExitCode), "keeps running"
			p.Expected, p.Actual = "running", fmt.Sprintf("exited with code %d", c.ExitCode)
		default:
			p.State, p.Check = health.Failed, "Compose healthcheck"
			p.Expected, p.Actual = "healthy", strings.TrimSpace(c.State+" "+c.Health)
		}
		if p.State == health.Healthy || p.State == health.Completed || p.State == health.Running {
			p.ReadyMS = health.MS(took)
		} else {
			ok = false
		}
		if p.State == health.Failed && first == nil {
			first = p
		}
		s.report.Dependencies = append(s.report.Dependencies, p)
	}
	if ok {
		s.a.ready("dependencies ready in %s", took.Round(100*time.Millisecond))
		return true
	}
	s.a.failed()
	// Explain the first failure with its own log and a fix.
	out := ""
	var ue *compose.UpError
	if errors.As(upErr, &ue) {
		out = ue.Output
	} else if upErr != nil {
		out = upErr.Error()
	}
	if first == nil {
		for _, p := range s.report.Dependencies {
			if p.State == health.NotStarted && p.Mode == "real" {
				first = p
				p.State = health.Failed
				break
			}
		}
	}
	if first == nil {
		for _, p := range s.report.Dependencies {
			if p.Mode == "real" {
				first = p
				p.State, p.ReadyMS = health.Failed, nil
				break
			}
		}
	}
	if first != nil && first.Actual == nil && upErr != nil {
		first.Actual = upErr.Error()
	}
	if first != nil {
		if lines, err := s.project.Logs(ctx, first.Name, logLines); err == nil && len(lines) > 0 {
			first.LogTail = lines
		} else if out != "" {
			first.LogTail = docker.TailLines([]byte(out), logLines)
		}
		first.Fix = composeFix(first.Name, out+"\n"+strings.Join(first.LogTail, "\n"), s.project)
	}
	return false
}

// ps reads the containers again for the published ports.
func (s *starter) ps(ctx context.Context, deps []string) map[string]*compose.Container {
	if len(deps) == 0 {
		return nil
	}
	ps, err := s.project.Ps(ctx)
	if err != nil {
		s.warn("", "couldn't read the published ports: "+err.Error(), "run docker compose -p "+s.project.Name+" ps")
		return nil
	}
	return ps
}

// composeFix turns what Compose said into the fix most likely to help.
func composeFix(name, out string, p *compose.Project) string {
	files := p.Files
	lo := strings.ToLower(out)
	switch {
	case docker.IsCertProblem(out):
		return "a build or pull failed on an unknown certificate authority, which usually means a proxy with its own certificate. Envstack passes the proxy and certificate to builds through .envstack/<instance>/compose.override.yaml; the Dockerfile must trust it (COPY --from=envstack-ca ca.crt /usr/local/share/ca-certificates/), or run the service on the host with go: instead"
	case strings.Contains(lo, "port is already allocated"), strings.Contains(lo, "address already in use"):
		return "a port " + name + " publishes is taken; stop what holds it (envstack down, or docker ps to find it), or let Compose pick the port (\"CONTAINER\" with no host port in " + strings.Join(files, ", ") + ")"
	case strings.Contains(lo, "pull access denied"), strings.Contains(lo, "manifest unknown"), strings.Contains(lo, "not found: manifest"):
		return "the image for " + name + " can't be pulled; check its image: name and tag in " + strings.Join(files, ", ")
	case strings.Contains(lo, "oomkilled"), strings.Contains(lo, "out of memory"), strings.Contains(lo, "exit code 137"), strings.Contains(lo, "exited with code 137"):
		return name + " ran out of memory; give Docker more memory, or lower the service's memory settings"
	case strings.Contains(lo, "unhealthy"), strings.Contains(lo, "timeout"):
		return name + " didn't pass its Compose healthcheck in time; read its log above, then raise --wait or fix the healthcheck in " + strings.Join(files, ", ")
	}
	return "read " + name + "'s log above; envstack logs " + name + " shows more, and docker compose -p " + p.Name + " ps -a shows every container"
}

// buildOverride hands the proxy and certificate bundle to the compose
// services that are built.
// autoPorts is, for up --ports auto, the ports list each compose
// dependency that fixes a host port gets instead: every container port
// on 127.0.0.1, on the host port the last up got while it's still free or
// still this instance's, else on one Compose picks.
func (s *starter) autoPorts(ctx context.Context, deps []string) map[string][]string {
	if !s.auto {
		return nil
	}
	var running map[string]*compose.Container
	reuse := s.old != nil && s.old.AutoPorts && len(s.old.Published) > 0
	if reuse {
		running, _ = s.project.Ps(ctx)
	}
	mine := map[int]bool{} // the host services' ports, picked already
	for _, p := range s.state.Ports {
		mine[p] = true
	}
	out := map[string][]string{}
	for _, n := range deps {
		cs := s.f.ComposeServices[n]
		if cs == nil {
			continue
		}
		fixed := false
		for _, h := range cs.Ports {
			fixed = fixed || h != 0
		}
		if !fixed {
			continue
		}
		var list []string
		for _, c := range cs.ContainerPorts() {
			host := ""
			if reuse {
				if p := s.old.Published[n][strconv.Itoa(c)]; p != 0 && !mine[p] && cs.Ports[c] != p {
					if rc := running[n]; (rc != nil && rc.Ports[c] == p) || portFree(p) {
						host = strconv.Itoa(p)
					}
				}
			}
			list = append(list, "127.0.0.1:"+host+":"+strconv.Itoa(c))
		}
		out[n] = list
	}
	return out
}

func (s *starter) buildOverride(ctx context.Context, deps []string, mocks []compose.Mock) error {
	ports := s.autoPorts(ctx, deps)
	var built []string
	for _, n := range deps {
		if cs := s.f.ComposeServices[n]; cs != nil && cs.Build {
			built = append(built, n)
		}
	}
	px := docker.FindProxy(os.LookupEnv)
	if len(built) == 0 {
		px = nil
	}
	if px == nil && len(mocks) == 0 && len(ports) == 0 {
		return nil
	}
	caDir := ""
	var proxyEnv map[string]string
	if px != nil {
		proxyEnv = px.Env
	}
	if px != nil && px.CAFile != "" {
		b, err := os.ReadFile(px.CAFile)
		if err != nil {
			return err
		}
		if err := s.inst.WriteFile(filepath.Join("ca", "ca.crt"), b, 0o644); err != nil {
			return err
		}
		caDir = s.inst.Rel("ca")
	}
	if px == nil {
		built = nil
	}
	b, err := compose.Override(compose.OverrideSpec{Built: built, ProxyEnv: proxyEnv, CADir: caDir, Mocks: mocks, Ports: ports})
	if err != nil {
		return err
	}
	if err := s.inst.WriteFile("compose.override.yaml", b, 0o644); err != nil {
		return err
	}
	s.project.Override = s.inst.Rel("compose.override.yaml")
	s.state.Override = s.project.Override
	if len(built) > 0 {
		s.a.progress("handed the proxy settings to the builds of %s (%s)", strings.Join(built, ", "), s.project.Override)
	}
	return nil
}

// startServices builds the host services, starts them step by step and
// checks the surfaces.
func (s *starter) startServices(ctx context.Context, real, shown *stackfile.Plan) error {
	shownBy := map[string]*stackfile.PlannedService{}
	for _, sv := range shown.Services {
		shownBy[sv.Name] = sv
	}
	parts := map[string]*health.Part{}
	for _, sv := range real.Services {
		p := s.servicePart(sv, shownBy[sv.Name].URL)
		parts[sv.Name] = p
		s.report.Services = append(s.report.Services, p)
	}
	if !s.depsOK() {
		blocker := s.firstFailed()
		for _, p := range s.report.Services {
			p.BlockedBy = blocker
		}
		return s.finish(ctx, shown, nil)
	}
	s.tServices = time.Now()
	if !s.build(ctx, real, parts) {
		return s.finish(ctx, shown, nil)
	}
	failed := ""
	for _, sv := range real.Services {
		p := parts[sv.Name]
		if failed != "" {
			p.BlockedBy = failed
			continue
		}
		switch {
		case sv.Mode == stackfile.Mock || (sv.Mode == stackfile.Stub && sv.Stub == "set"):
			// The mock was checked with the dependencies; a set stub runs
			// nothing. A mock that failed blocks the services after it.
			if p.State == health.Failed {
				failed = sv.Name
			}
			continue
		case sv.Mode == stackfile.Stub:
			st, err := s.stubService(sv.Name, sv.Stub, sv.Port)
			if err != nil {
				return err
			}
			if !s.run(ctx, st, st, p) {
				failed = sv.Name
			}
			continue
		}
		if !s.run(ctx, sv, shownBy[sv.Name], p) {
			failed = sv.Name
		}
	}
	fresh := !points.Exists(s.inst.Path(), points.Default)
	closed := failed == "" && s.savePoint(ctx, real)
	if failed == "" && fresh && s.f.Data != nil && s.f.Data.Default != "" && points.Exists(s.inst.Path(), points.Default) {
		// The stack names a dataset to start with, and the data is new.
		s.a.progress("loading dataset %s", s.f.Data.Default)
		if doc, err := s.loadDataset(ctx, real, s.f.Data.Default, nil, ""); err != nil {
			fix := "fix it, then run envstack data load " + s.f.Data.Default
			var ce *cliError
			if errors.As(err, &ce) && ce.Fix != "" {
				fix = ce.Fix
			}
			s.warn("", "dataset "+s.f.Data.Default+" didn't load: "+err.Error(), fix)
		} else {
			s.report.Reset = doc.Reset
			s.report.Dataset = doc.Dataset
		}
		closed = true
	}
	if closed {
		// Saving closed connections the services held: check that each
		// opened a new one.
		for i, sv := range real.Services {
			if sv.Mode != stackfile.Real {
				continue
			}
			if p := s.serviceCheck(ctx, sv, shownBy[sv.Name]); p.State != health.Healthy {
				s.report.Services[i] = p
			}
		}
	}
	return s.finish(ctx, shown, real)
}

// build runs each service's build_first step and go build, the Go builds
// side by side.
func (s *starter) build(ctx context.Context, real *stackfile.Plan, parts map[string]*health.Part) bool {
	for _, sv := range real.Services {
		if sv.BuildFirst == nil {
			continue
		}
		dir := filepath.Join(s.f.Dir, sv.BuildFirst.Dir)
		s.a.waiting("%s: running %s in %s", sv.Name, sv.BuildFirst.Run, rel(s.f.Dir, dir))
		if out, err := proc.Shell(ctx, dir, sv.BuildFirst.Run); err != nil {
			p := parts[sv.Name]
			p.State, p.Check, p.Actual = health.Failed, "build_first: "+sv.BuildFirst.Run, err.Error()
			p.LogTail = docker.TailLines(out, logLines)
			p.Fix = "the build_first step failed; run it by hand in " + rel(s.f.Dir, dir) + " and fix what it says"
			s.a.failed()
			s.blockRest(sv.Name)
			return false
		}
	}
	type result struct {
		name   string
		out    []byte
		err    error
		took   time.Duration
		reused bool
	}
	var wg sync.WaitGroup
	results := make(chan result, len(real.Services))
	n := 0
	for _, sv := range real.Services {
		if sv.Build == "" {
			continue
		}
		n++
		wg.Add(1)
		go func(sv *stackfile.PlannedService) {
			defer wg.Done()
			t := time.Now()
			reused, out, err := proc.BuildCached(ctx, s.f.Dir, sv.Build, filepath.Join(sv.Dir, sv.Command[0]))
			results <- result{sv.Name, out, err, time.Since(t), reused}
		}(sv)
	}
	if n == 0 {
		return true
	}
	s.a.waiting("building %s on the host", plural(n, "Go service"))
	wg.Wait()
	close(results)
	var failed []result
	var reused []string
	for r := range results {
		if r.err != nil {
			failed = append(failed, r)
		}
		if r.reused {
			reused = append(reused, r.name)
		}
	}
	if len(failed) == 0 {
		if len(reused) > 0 {
			sort.Strings(reused)
			s.a.progress("reused the build of %s: its source hasn't changed", strings.Join(reused, ", "))
		}
		return true
	}
	s.a.failed()
	sort.Slice(failed, func(i, j int) bool { return failed[i].name < failed[j].name })
	for _, r := range failed {
		p := parts[r.name]
		p.State, p.Check, p.Actual = health.Failed, "go build", r.err.Error()
		p.LogTail = docker.TailLines(r.out, logLines)
		p.Fix = "go build failed for " + r.name + "; the log tail has the compiler's message"
		if docker.IsCertProblem(string(r.out)) {
			p.Fix = "go couldn't download modules over TLS; set GOPROXY, or trust the proxy's certificate (SSL_CERT_FILE)"
		}
	}
	s.blockRest(failed[0].name)
	return false
}

// blockRest marks every service still not started as blocked by name.
func (s *starter) blockRest(name string) {
	for _, p := range s.report.Services {
		if p.State == health.NotStarted && p.Name != name {
			p.BlockedBy = name
		}
	}
}

// run starts one service and waits for its ready check.
func (s *starter) run(ctx context.Context, sv, shown *stackfile.PlannedService, p *health.Part) bool {
	logRel := s.inst.Rel("logs", sv.Name+".log")
	// Something else on the port would answer the ready check in the
	// service's place, so a taken port stops it before it starts.
	if sv.Port > 0 {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", sv.Port))
		if err != nil {
			p.State, p.Check, p.Expected = health.Failed, fmt.Sprintf("port %d is free", sv.Port), "free"
			p.Actual = "in use by another process"
			p.Fix = fmt.Sprintf("stop what holds port %d (lsof -i :%d), run envstack down if it is an earlier up, or give %s another port", sv.Port, sv.Port, sv.Name)
			return false
		}
		l.Close()
	}
	if sv.Config != nil {
		if err := writeConfig(s.f, sv); err != nil {
			p.State, p.Check, p.Actual = health.Failed, "write "+sv.Config.Out, err.Error()
			p.Fix = "check " + sv.Config.From + " is a YAML mapping and every set key fits it (envstack plan lists the keys)"
			return false
		}
	}
	pr, err := proc.Start(filepath.Join(s.f.Dir, sv.Dir), sv.Command, sv.Env, filepath.Join(s.f.Dir, logRel))
	if err != nil {
		p.State, p.Check, p.Actual = health.Failed, "start "+shown.Command[0], err.Error()
		p.Fix = "the command couldn't start; check that " + sv.Command[0] + " exists and is on PATH"
		return false
	}
	s.state.Services = append(s.state.Services, &instance.ServiceState{Name: sv.Name, Pid: pr.Pid, Ident: pr.Ident, Log: logRel, URL: shown.URL})
	if err := s.inst.SaveState(s.state); err != nil {
		s.warn(sv.Name, "couldn't save the instance state: "+err.Error(), "")
	}
	probe := probeFor(sv, filepath.Join(s.f.Dir, readyDir(sv)))
	shownProbe := probeFor(shown, "")
	p.Check = shownProbe.Describe()
	s.a.waiting("started %s (pid %d), waiting for %s", sv.Name, pr.Pid, p.Check)
	r := health.Wait(ctx, probe, pr.Exited)
	if r.Ready {
		s.a.progressLive().Finish(fmt.Sprintf("%s is ready (pid %d, %s)", sv.Name, pr.Pid, p.Check))
		p.State, p.ReadyMS, p.Check = health.Healthy, health.MS(r.Took), ""
		return true
	}
	s.a.failed()
	p.State, p.Actual = health.Failed, r.Actual
	p.Expected = probe.Expected()
	p.LogTail = docker.Tail(filepath.Join(s.f.Dir, logRel), logLines)
	switch {
	case ctx.Err() != nil:
		p.Actual = "envstack " + s.command() + " was interrupted"
		p.Fix = "envstack " + s.command() + " stopped before " + sv.Name + " was ready; envstack status shows what is running, and envstack restart " + sv.Name + " starts it again"
	case r.Exited:
		p.ExitCode = intp(pr.ExitCode())
		p.Actual = fmt.Sprintf("exited with code %d before it was ready", pr.ExitCode())
		p.Fix = sv.Name + " stopped on its own; the log tail says why"
		if lt := strings.ToLower(strings.Join(p.LogTail, "\n")); strings.Contains(lt, "address already in use") {
			p.Fix = fmt.Sprintf("port %d is taken; run envstack down, or stop what holds it (lsof -i :%d)", sv.Port, sv.Port)
		}
	default:
		p.Fix = fmt.Sprintf("%s didn't pass %s within %s; check that it listens on port %d (set its address with ${port} in env or command) and read the log tail", sv.Name, p.Check, probe.Timeout, sv.Port)
	}
	return false
}

func probeFor(sv *stackfile.PlannedService, dir string) health.Probe {
	c := sv.Ready
	p := health.Probe{Command: c.Command, Dir: dir}
	if c.HTTP != "" {
		p.Method, p.HTTP = stackfile.SplitMethod(c.HTTP)
	}
	if c.Expect != nil {
		p.Status, p.Body = c.Expect.Status, c.Expect.BodyContains
	}
	p.Interval, _ = time.ParseDuration(c.Interval)
	p.Timeout, _ = time.ParseDuration(c.Timeout)
	if c.HTTP == "" && len(c.Command) == 0 {
		p.TCP = fmt.Sprintf("%s:%d", stackfile.DefaultHost, sv.Port)
	}
	if len(c.Command) > 0 {
		env := os.Environ()
		for k, v := range sv.Env {
			env = append(env, k+"="+v)
		}
		p.Env = env
	}
	return p
}

func (s *starter) depsOK() bool {
	for _, p := range s.report.Dependencies {
		if p.State == health.Failed || p.State == health.NotStarted {
			return false
		}
	}
	return true
}

func (s *starter) firstFailed() string {
	for _, p := range s.report.Dependencies {
		if p.State == health.Failed {
			return p.Name
		}
	}
	return ""
}

// finish checks the surfaces when everything is up, writes the report
// and the vars, and prints the report.
func (s *starter) finish(ctx context.Context, shown, real *stackfile.Plan) error {
	s.stubWarnings()
	healthy := s.depsOK()
	for _, p := range s.report.Services {
		if p.State != health.Healthy && p.State != health.Stubbed {
			healthy = false
		}
	}
	if s.cmd != "" && s.report.Reset.Failed() {
		healthy = false // a failed save at up only warns
	}
	if !s.tServices.IsZero() {
		s.times.ServicesMS = time.Since(s.tServices).Milliseconds()
	}
	tSurf := time.Now()
	var so *health.SurfaceOptions
	if shown != nil {
		for _, sf := range shown.Surfaces {
			if !healthy || ctx.Err() != nil {
				s.report.Surfaces = append(s.report.Surfaces, &health.Surface{Name: sf.Name, URL: sf.URL, State: "not_checked",
					Fix: "checked once every part is healthy"})
				continue
			}
			url := sf.URL
			if real != nil {
				for _, rs := range real.Surfaces {
					if rs.Name == sf.Name {
						url = rs.URL
					}
				}
			}
			if so == nil {
				so = s.surfaceOptions()
			}
			r := health.CheckSurface(ctx, sf.Name, url, sf.Checks, *so)
			r.URL = sf.URL
			if url != sf.URL {
				// The real address may hold a password; the report shows
				// the masked one.
				hide := strings.NewReplacer(strings.TrimRight(url, "/"), strings.TrimRight(sf.URL, "/"))
				r.Fix = hide.Replace(r.Fix)
				for _, c := range r.Checks {
					if a, ok := c.Actual.(string); ok {
						c.Actual = hide.Replace(a)
					}
				}
			}
			if r.State == health.Failed {
				healthy = false
			}
			s.report.Surfaces = append(s.report.Surfaces, r)
		}
	}
	s.times.SurfacesMS = time.Since(tSurf).Milliseconds()
	s.report.Timings = &s.times
	s.report.Healthy = healthy
	s.report.TookMS = time.Since(s.start).Milliseconds()
	if s.state != nil {
		s.state.URLs = map[string]string{}
		for _, p := range append(append([]*health.Part{}, s.report.Dependencies...), s.report.Services...) {
			if p.URL != "" {
				s.state.URLs[p.Name] = p.URL
			}
		}
		if err := s.inst.SaveState(s.state); err != nil {
			return err
		}
	}
	if b, err := jsonBytes(s.report); err == nil {
		_ = s.inst.WriteFile("report.json", b, 0o644)
	}
	if real != nil && healthy {
		if err := s.writeVars(real); err != nil {
			s.warn("", "couldn't write vars.env: "+err.Error(), "")
		}
	}
	if err := s.a.result(s.report, func(w io.Writer) { printReport(w, s.report, s.inst) }); err != nil {
		return err
	}
	if !healthy {
		return errUnhealthy
	}
	return nil
}

// writeVars writes the outputs, with their real values, for Proofstack
// and shells. The file is only readable by its owner.
func (s *starter) writeVars(real *stackfile.Plan) error {
	var b strings.Builder
	b.WriteString("# Written by envstack " + s.command() + " for instance " + real.Instance + ". Real values: keep this file out of logs.\n")
	keys := make([]string, 0, len(real.Outputs))
	for k := range real.Outputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, real.Outputs[k])
	}
	// The loaded dataset's outputs follow; a stack output of the same
	// name wins.
	if outs := datasetOutputs(s.inst); len(outs) > 0 {
		fmt.Fprintf(&b, "# From the dataset loaded with envstack data load.\n")
		dk := make([]string, 0, len(outs))
		for k := range outs {
			if _, taken := real.Outputs[k]; !taken {
				dk = append(dk, k)
			}
		}
		sort.Strings(dk)
		for _, k := range dk {
			fmt.Fprintf(&b, "%s=%s\n", k, outs[k])
		}
	}
	return s.inst.WriteFile("vars.env", []byte(b.String()), 0o600)
}

func (s *starter) command() string {
	if s.cmd == "" {
		return "up"
	}
	return s.cmd
}

func newReport(f *stackfile.File, name string) *health.Report {
	return &health.Report{Schema: health.SchemaID, Stack: f.Name, Instance: name,
		Dependencies: []*health.Part{}, Services: []*health.Part{}, Surfaces: []*health.Surface{}, Warnings: []*health.Warning{}}
}

// surfaceOptions finds Hurl for the surfaces' Hurl checks: the pinned one
// when the stack file pins it, else the one on PATH.
func (s *starter) surfaceOptions() *health.SurfaceOptions {
	o := &health.SurfaceOptions{Dir: s.f.Dir, Deadline: s.surfaceWait}
	needs := false
	for _, sf := range s.f.Surfaces {
		for _, c := range sf.Checks {
			needs = needs || c.Hurl != ""
		}
	}
	if !needs {
		return o
	}
	if s.f.Tools["hurl"] != nil {
		doc, err := s.a.ensureTools(s.f)
		if err != nil {
			o.HurlFix = "Envstack couldn't fetch the pinned Hurl: " + err.Error() + "; run envstack tools to see why"
			return o
		}
		for _, t := range doc.Tools {
			if t.Name == "hurl" {
				o.Hurl = t.Bin
			}
		}
		return o
	}
	if bin, err := exec.LookPath("hurl"); err == nil {
		o.Hurl = bin
	} else {
		o.HurlFix = "install Hurl (https://hurl.dev), or pin it under tools: hurl: in the stack file so Envstack fetches it"
	}
	return o
}

func (s *starter) warn(part, msg, fix string) {
	s.warnMu.Lock()
	defer s.warnMu.Unlock()
	s.report.Warnings = append(s.report.Warnings, &health.Warning{Part: part, Message: msg, Fix: fix})
	s.a.progressLive().Warn(msg)
}

func printReport(w io.Writer, r *health.Report, inst *instance.Instance) {
	st := term.For(w)
	verdict := st.Green("healthy")
	if !r.Healthy {
		verdict = st.Red("NOT healthy")
	}
	took := (time.Duration(r.TookMS) * time.Millisecond).Round(100 * time.Millisecond)
	fmt.Fprintf(w, "%s%s (instance %s) is %s, after %s.\n", st.Mark(map[bool]string{true: "healthy", false: "failed"}[r.Healthy]), st.Bold(r.Stack), r.Instance, verdict, took)
	if r.Driver != nil && r.Driver.Name == driverNative {
		fmt.Fprintf(w, "Dependencies run as local processes (native driver): %s.\n", r.Driver.Reason)
	}
	if r.Docker != nil && r.Docker.StartedByEnvstack {
		fmt.Fprintf(w, "Docker %s: Envstack started the daemon.\n", r.Docker.Version)
	}
	section := func(title string, parts []*health.Part) {
		if len(parts) == 0 {
			return
		}
		fmt.Fprintf(w, "\n%s:\n", st.Bold(title))
		for _, p := range parts {
			line := fmt.Sprintf("  %s%-14s %s", st.Mark(string(p.State)), p.Name, st.State(fmt.Sprintf("%-11s", p.State)))
			if p.URL != "" {
				line += " " + st.Blue(p.URL)
			}
			if p.ReadyMS != nil {
				line += st.Dim(fmt.Sprintf("  (ready in %s)", (time.Duration(*p.ReadyMS) * time.Millisecond).Round(100*time.Millisecond)))
			}
			if p.BlockedBy != "" {
				line += st.Dim("  (waits on " + p.BlockedBy + ")")
			}
			fmt.Fprintln(w, line)
			if p.State == health.Failed {
				if p.Check != "" {
					fmt.Fprintf(w, "    %s %s, expected %v, got %s\n", st.Dim("check:"), p.Check, p.Expected, st.Red(fmt.Sprint(p.Actual)))
				}
				for _, l := range p.LogTail {
					fmt.Fprintf(w, "    %s %s\n", st.Dim("|"), l)
				}
				if p.Fix != "" {
					fmt.Fprintf(w, "    %s %s\n", st.Amber("fix:"), p.Fix)
				}
			}
		}
	}
	section("Dependencies", r.Dependencies)
	section("Services", r.Services)
	printReset(w, r.Reset)
	if len(r.Surfaces) > 0 {
		fmt.Fprintf(w, "\n%s:\n", st.Bold("Surfaces"))
		for _, sf := range r.Surfaces {
			fmt.Fprintf(w, "  %s%-14s %s %s\n", st.Mark(string(sf.State)), sf.Name, st.State(fmt.Sprintf("%-11s", sf.State)), st.Blue(sf.URL))
			for _, c := range sf.Checks {
				fmt.Fprintf(w, "    %s%s %s", st.Mark(string(c.State)), st.State(fmt.Sprintf("%-6s", c.State)), c.Check)
				if c.State == "failed" {
					fmt.Fprintf(w, " (expected %v, got %s)", c.Expected, st.Red(fmt.Sprint(c.Actual)))
				}
				fmt.Fprintln(w)
			}
		}
	}
	if len(r.Warnings) > 0 {
		fmt.Fprintf(w, "\n%s:\n", st.Bold("Warnings"))
		for _, x := range r.Warnings {
			fmt.Fprintf(w, "  %s %s\n", st.Amber("-"), x.Message)
		}
	}
	fmt.Fprintf(w, "\n%s %s. Stop it all with %s.\n", st.Dim("Report:"), inst.Rel("report.json"), st.Bold("envstack down --instance "+r.Instance))
}

// portMemo hands out free ports, and the same ones again after replay,
// so the plan with real values and the plan that is shown agree.
type portMemo struct {
	pick  func() (int, error)
	given []int
	i     int
}

func (m *portMemo) next() (int, error) {
	if m.i < len(m.given) {
		m.i++
		return m.given[m.i-1], nil
	}
	p, err := m.pick()
	if err != nil {
		return 0, err
	}
	m.given = append(m.given, p)
	m.i++
	return p, nil
}

func (m *portMemo) replay() { m.i = 0 }

func intp(n int) *int { return &n }

func rel(dir, path string) string {
	if r, err := filepath.Rel(dir, path); err == nil {
		return filepath.ToSlash(r)
	}
	return path
}

func lockError(err error) error {
	var le *instance.LockedError
	if errors.As(err, &le) {
		return &cliError{Code: exitBadInput, Message: err.Error(),
			Fix: "wait for that command to finish, then run this one again; another instance (--instance NAME) can run alongside"}
	}
	return err
}

func dockerError(err error) error {
	var me *docker.MissingError
	if errors.As(err, &me) {
		return &errToolMissing{tool: me.Tool, fix: me.Fix}
	}
	var de *docker.DaemonError
	if errors.As(err, &de) {
		msg := de.Message
		if len(de.LogTail) > 0 {
			msg += "; its log ends: " + de.LogTail[len(de.LogTail)-1]
		}
		return &cliError{Code: exitToolMissing, Message: msg, Fix: de.Fix}
	}
	return err
}

// lockWait is how long a command waits for another one on the same
// instance before it refuses: short, so agents get a clear answer.
// ENVSTACK_LOCK_WAIT changes it, like ENVSTACK_LOCK_WAIT=0s to refuse at
// once.
var lockWait = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("ENVSTACK_LOCK_WAIT")); err == nil && d >= 0 {
		return d
	}
	return 3 * time.Second
}()

// lockHolder says who holds the lock, for a refused command to name.
func lockHolder() string {
	return fmt.Sprintf("pid %d, envstack %s", os.Getpid(), strings.Join(os.Args[1:], " "))
}

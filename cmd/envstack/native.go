package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/docker"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/proc"
	"github.com/JustinTurkaly/proofstack/envstack/recipe"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// The drivers that run the dependencies.
const (
	driverDocker = "docker" // Compose, through the repo's compose file
	driverNative = "native" // local processes, from each dependency's native: block
	driverAuto   = "auto"   // docker when the daemon answers, else native when it can
)

// pickDriver decides how up runs the dependencies, and says why. deps are
// the real dependencies up starts; mocks counts the WireMocks it adds.
func (s *starter) pickDriver(ctx context.Context, want string, deps []string, mocks int) (string, string, error) {
	missing := s.f.NativeMissing(deps)
	switch want {
	case driverDocker:
		return driverDocker, "--driver docker", nil
	case driverNative:
		if len(missing) > 0 {
			return "", "", &cliError{Code: exitBadInput,
				Message: fmt.Sprintf("--driver native can't run %s: no native: block", strings.Join(missing, ", ")),
				Fix:     "give each dependency a native: block with the command that runs it (envstack schema stack shows its keys), or use --driver docker"}
		}
		if mocks > 0 {
			return "", "", nativeMockError()
		}
		return driverNative, "--driver native", nil
	}
	if len(deps)+mocks == 0 {
		return "", "", nil // nothing to run either way
	}
	if docker.Answers(ctx) {
		return driverDocker, "the Docker daemon answers", nil
	}
	switch {
	case len(missing) > 0:
		return driverDocker, fmt.Sprintf("the Docker daemon isn't answering, but %s has no native: block, so up uses Docker", strings.Join(missing, ", ")), nil
	case mocks > 0:
		return driverDocker, "the Docker daemon isn't answering, but this environment mocks a part with WireMock, which runs in Docker", nil
	}
	return driverNative, "the Docker daemon isn't answering, and every dependency has a native: block", nil
}

func nativeMockError() *cliError {
	return &cliError{Code: exitBadInput,
		Message: "the native driver can't run mocks: WireMock runs in Docker",
		Fix:     "use --driver docker, or pick an environment that runs the mocked parts for real or as stubs"}
}

// nativeDep is one dependency as the native driver runs it.
type nativeDep struct {
	name    string
	spec    *stackfile.Native
	oneShot bool
	ports   map[int]int // container port to host port
	vars    stackfile.NativeVars
	argv    []string
	env     map[string]string
	dir     string
	log     string     // relative to the stack file's folder
	exit    string     // relative to the stack file's folder
	init    [][]string // run before the process starts, such as initdb
	key     string     // sums up argv, env, dir, setup and ports; see ServiceState.Spec
}

// nativeDeps resolves every dependency's native block for this instance.
// Ports a running process from the last up holds are kept; the rest are
// the compose file's fixed ports, or free ones (always with --ports auto).
func (s *starter) nativeDeps(ctx context.Context, deps []string, taken []int, old *instance.State) ([]*nativeDep, error) {
	used := map[int]bool{}
	for _, p := range taken {
		used[p] = true
	}
	var out []*nativeDep
	for _, n := range deps {
		d := s.f.Dependencies[n]
		nd := &nativeDep{name: n, spec: d.Native, oneShot: d.Wait == "completed", ports: map[int]int{},
			log: s.inst.Rel("logs", n+".log"), exit: s.inst.Rel("logs", n+".exit")}
		var prev map[string]int
		if old != nil && old.Driver == driverNative {
			prev = old.Published[n]
		}
		cports := s.f.DepPorts(n)
		if d.Native.Recipe != "" {
			cports = append(append([]int{}, cports...), recipe.ExtraPorts(d.Native.Recipe, cports)...)
		}
		for _, c := range cports {
			h := 0
			if p, ok := prev[strconv.Itoa(c)]; ok && !used[p] {
				h = p
			} else if !s.auto {
				h = s.fixedPort(n, c)
			}
			if h == 0 || used[h] {
				p, err := freePort(used)
				if err != nil {
					return nil, err
				}
				h = p
			}
			used[h] = true
			nd.ports[c] = h
		}
		out = append(out, nd)
	}
	for _, nd := range out {
		if nd.spec.Recipe != "" {
			spec, err := s.recipeSpec(ctx, nd.name, nd.spec)
			if err != nil {
				return nil, err
			}
			nd.spec = spec
		}
	}
	all := allPorts(s.state)
	for _, nd := range out {
		all[nd.name] = nd.ports
	}
	for _, nd := range out {
		if err := nd.resolve(s.f, s.inst, all); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// fixedPort is the host port the compose or stack file fixes for a
// dependency's container port, or 0.
func (s *starter) fixedPort(dep string, container int) int {
	if cs := s.f.ComposeServices[dep]; cs != nil {
		return cs.Ports[container]
	}
	return s.f.FixedDepPort(dep, container)
}

func freePort(used map[int]bool) (int, error) {
	for i := 0; i < 50; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, err
		}
		p := l.Addr().(*net.TCPAddr).Port
		l.Close()
		if !used[p] {
			return p, nil
		}
	}
	return 0, errors.New("no free port after 50 tries")
}

// resolve fills in the command, environment and folder from the block.
func (nd *nativeDep) resolve(f *stackfile.File, inst *instance.Instance, all map[string]map[int]int) error {
	nd.vars = stackfile.NativeVars{Host: stackfile.DefaultHost, Ports: nd.ports, Data: inst.Path("data", nd.name), Dir: f.Dir, Deps: all}
	exp := func(where, v string) (string, error) {
		out, err := stackfile.ExpandNative(v, nd.vars)
		if err != nil {
			return "", fmt.Errorf("dependencies.%s.native.%s: %w", nd.name, where, err)
		}
		return out, nil
	}
	run := []string(nd.spec.Run)
	if len(run) == 1 {
		v, err := expandShell(run[0], nd.vars)
		if err != nil {
			return fmt.Errorf("dependencies.%s.native.run: %w", nd.name, err)
		}
		nd.argv = []string{"sh", "-c", v}
	} else {
		for _, a := range run {
			v, err := exp("run", a)
			if err != nil {
				return err
			}
			nd.argv = append(nd.argv, v)
		}
	}
	nd.env = map[string]string{}
	for k, v := range nd.spec.Env {
		x, err := exp("env."+k, fmt.Sprint(v))
		if err != nil {
			return err
		}
		nd.env[k] = x
	}
	for i, c := range nd.spec.Init {
		argv, err := expandArgv(c, nd.vars)
		if err != nil {
			return fmt.Errorf("dependencies.%s.native.init[%d]: %w", nd.name, i, err)
		}
		nd.init = append(nd.init, argv)
	}
	nd.dir = f.Dir
	if nd.spec.Dir != "" && nd.spec.Recipe != "wiremock" {
		nd.dir = filepath.Join(f.Dir, nd.spec.Dir)
	}
	nd.key = nativeKey(nd)
	return nil
}

// nativeKey sums up what a process is started with, so a process kept
// from the last up is restarted when its command, env, folder, setup or
// ports changed.
func nativeKey(nd *nativeDep) string {
	h := sha256.New()
	fmt.Fprintf(h, "%q\n%q\n", nd.argv, nd.dir)
	keys := make([]string, 0, len(nd.env))
	for k := range nd.env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "%q=%q\n", k, nd.env[k])
	}
	for _, s := range nd.spec.Setup {
		fmt.Fprintf(h, "setup %q\n", []string(s))
	}
	cs := make([]int, 0, len(nd.ports))
	for c := range nd.ports {
		cs = append(cs, c)
	}
	sort.Ints(cs)
	for _, c := range cs {
		fmt.Fprintf(h, "port %d=%d\n", c, nd.ports[c])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// expandArgv expands a command's ${...} references. A one-string command
// runs with sh -c; the script of any sh -c command is expanded with shell
// quoting, so a folder with a space in it stays one word.
func expandArgv(c stackfile.StrList, v stackfile.NativeVars) ([]string, error) {
	argv := append([]string{}, c...)
	if len(argv) == 1 {
		argv = []string{"sh", "-c", argv[0]}
	}
	for j, a := range argv {
		var x string
		var err error
		if j == 2 && argv[0] == "sh" && argv[1] == "-c" {
			x, err = expandShell(a, v)
		} else {
			x, err = stackfile.ExpandNative(a, v)
		}
		if err != nil {
			return nil, err
		}
		argv[j] = x
	}
	return argv, nil
}

// shellSafe is what a value may hold and still go into a shell line as is.
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]*$`)

// expandShell is ExpandNative for a one-string command that sh -c runs:
// a value with spaces or shell characters goes in single-quoted, so a
// folder with a space in it, or an env value, stays one word.
func expandShell(s string, v stackfile.NativeVars) (string, error) {
	var bad error
	out := nativeRefShell.ReplaceAllStringFunc(s, func(m string) string {
		val, err := stackfile.ExpandNative(m, v)
		if err != nil && bad == nil {
			bad = err
		}
		if shellSafe.MatchString(val) {
			return val
		}
		return "'" + strings.ReplaceAll(val, "'", `'\''`) + "'"
	})
	return out, bad
}

var nativeRefShell = regexp.MustCompile(`\$\{[^}]*\}`)

// probe is how to tell the dependency is ready: its ready: check, else a
// connection to its first port. ok is false when there is nothing to
// check: no ready: and no port.
func (nd *nativeDep) probe(timeout time.Duration) (health.Probe, bool, error) {
	p := health.Probe{Timeout: timeout, Dir: nd.dir}
	first := 0
	if len(nd.ports) > 0 {
		cs := make([]int, 0, len(nd.ports))
		for c := range nd.ports {
			cs = append(cs, c)
		}
		sort.Ints(cs)
		first = nd.ports[cs[0]]
	}
	c := nd.spec.Ready
	if c == nil || (c.HTTP == "" && len(c.Command) == 0) {
		if first == 0 {
			return p, false, nil
		}
		p.TCP = fmt.Sprintf("%s:%d", stackfile.DefaultHost, first)
	}
	if c != nil {
		if t, err := time.ParseDuration(c.Timeout); err == nil && t > 0 && t < timeout {
			p.Timeout = t
		}
		p.Interval, _ = time.ParseDuration(c.Interval)
		if c.Expect != nil {
			p.Status, p.Body = c.Expect.Status, c.Expect.BodyContains
		}
		if c.HTTP != "" {
			m, target := stackfile.SplitMethod(c.HTTP)
			target, err := stackfile.ExpandNative(target, nd.vars)
			if err != nil {
				return p, false, err
			}
			if !strings.Contains(target, "://") {
				if first == 0 {
					return p, false, fmt.Errorf("dependencies.%s.native.ready.http is a path, but %s publishes no port", nd.name, nd.name)
				}
				target = fmt.Sprintf("http://%s:%d%s", stackfile.DefaultHost, first, target)
			}
			p.Method, p.HTTP = m, target
		}
		for _, a := range c.Command {
			v, err := stackfile.ExpandNative(a, nd.vars)
			if err != nil {
				return p, false, err
			}
			p.Command = append(p.Command, v)
		}
		if len(p.Command) > 0 {
			p.Env = nd.environ()
		}
	}
	return p, true, nil
}

func (nd *nativeDep) environ() []string {
	env := os.Environ()
	for k, v := range nd.env {
		env = append(env, k+"="+v)
	}
	return env
}

// startNativeDeps runs the dependencies as local processes: the long
// running ones together, each until its ready check passes, then the
// one-shots in order, each until it exits 0. It reports each and returns
// false when one isn't ready.
func (s *starter) startNativeDeps(ctx context.Context, nds []*nativeDep, old *instance.State) bool {
	t := time.Now()
	parts := make([]*health.Part, len(nds))
	for i, nd := range nds {
		parts[i] = &health.Part{Name: nd.name, Mode: stackfile.Real, State: health.NotStarted}
		s.report.Dependencies = append(s.report.Dependencies, parts[i])
	}
	type started struct {
		i  int
		nd *nativeDep
		pr *proc.Proc // nil when kept from the last up
	}
	var long []started
	ok := true
	// Long-running ones first, kept from the last up while still running.
	for i, nd := range nds {
		if nd.oneShot {
			continue
		}
		if prev := oldNative(old, nd.name); prev != nil && proc.Running(prev.Pid, prev.Ident) {
			if prev.Spec != "" && prev.Spec == nd.key {
				long = append(long, started{i, nd, nil})
				s.a.progress("%s is still running from the last up (pid %d); kept", nd.name, prev.Pid)
				continue
			}
			// Its command, env, setup or ports changed: start it again.
			proc.Stop(prev.Pid, prev.Ident, 10*time.Second)
			s.a.progress("stopped %s from the last up: its native: block or ports changed", nd.name)
		}
		pr, err := s.spawnNative(nd, parts[i])
		if err != nil {
			ok = false
			continue
		}
		long = append(long, started{i, nd, pr})
	}
	if err := s.inst.SaveState(s.state); err != nil {
		s.warn("", "couldn't save the instance state: "+err.Error(), "")
	}
	if len(long) > 0 {
		s.a.waiting("started %s as local processes, waiting until ready", strings.Join(nativeNames(long, func(x started) string { return x.nd.name }), ", "))
	}
	var wg sync.WaitGroup
	for _, x := range long {
		wg.Add(1)
		go func(x started) {
			defer wg.Done()
			var exited <-chan struct{}
			if x.pr != nil {
				exited = x.pr.Exited
			}
			s.waitNative(ctx, x.nd, x.pr, exited, parts[x.i], t)
		}(x)
	}
	wg.Wait()
	for _, x := range long {
		if parts[x.i].State == health.Failed {
			ok = false
		}
	}
	// Then the one-shots, such as a setup job, in the stack file's order.
	for i, nd := range nds {
		if !nd.oneShot || !ok {
			continue
		}
		pr, err := s.spawnNative(nd, parts[i])
		if err != nil {
			ok = false
			continue
		}
		left := s.wait - time.Since(t)
		if left < 10*time.Second {
			left = 10 * time.Second
		}
		select {
		case <-pr.Exited:
		case <-time.After(left):
		case <-ctx.Done():
		}
		p := parts[i]
		switch code := pr.ExitCode(); {
		case code == 0:
			p.State, p.ExitCode, p.ReadyMS = health.Completed, intp(0), health.MS(time.Since(t))
		case code > 0:
			p.State, p.ExitCode, p.Check, p.Expected, p.Actual = health.Failed, intp(code), "exits 0", 0, code
			p.LogTail = docker.Tail(filepath.Join(s.f.Dir, nd.log), logLines)
			p.Fix = nd.name + " exited with code " + strconv.Itoa(code) + "; its log tail says why. Fix its native: run command, then envstack up again"
			ok = false
		default:
			p.State, p.Check, p.Expected = health.Failed, "exits 0", "exited with code 0"
			p.Actual = "still running after " + left.Round(time.Second).String()
			if ctx.Err() != nil {
				p.Actual = "envstack " + s.command() + " was interrupted"
			}
			p.LogTail = docker.Tail(filepath.Join(s.f.Dir, nd.log), logLines)
			p.Fix = nd.name + " is a one-shot (wait: completed) and didn't finish; check its native: run command ends on its own"
			ok = false
		}
	}
	took := time.Since(t)
	s.times.DependenciesMS = took.Milliseconds()
	if ok {
		s.a.ready("dependencies ready in %s, as local processes", took.Round(100*time.Millisecond))
		return true
	}
	s.a.failed()
	return false
}

func nativeNames[T any](xs []T, name func(T) string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = name(x)
	}
	return out
}

// setNative records a native process in the state, in place of one by
// the same name, such as one kept from the last up that had to restart.
func setNative(st *instance.State, n *instance.ServiceState) {
	for i, x := range st.Native {
		if x.Name == n.Name {
			st.Native[i] = n
			return
		}
	}
	st.Native = append(st.Native, n)
}

func oldNative(old *instance.State, name string) *instance.ServiceState {
	if old == nil || old.Driver != driverNative {
		return nil
	}
	for _, n := range old.Native {
		if n.Name == name {
			return n
		}
	}
	return nil
}

// spawnNative starts one dependency's process and records it at once,
// so down can stop it even if this up is killed.
func (s *starter) spawnNative(nd *nativeDep, p *health.Part) (*proc.Proc, error) {
	if err := os.MkdirAll(nd.vars.Data, 0o755); err != nil {
		p.State, p.Check, p.Actual = health.Failed, "make "+s.inst.Rel("data", nd.name), err.Error()
		p.Fix = "check that " + s.inst.Rel("data") + " can be written"
		return nil, err
	}
	for c, h := range nd.ports {
		if !portFree(h) {
			p.State, p.Check, p.Expected, p.Actual = health.Failed, fmt.Sprintf("port %d is free", h), "free", "in use by another process"
			p.Fix = fmt.Sprintf("stop what holds port %d (lsof -i :%d), run envstack down if it is an earlier up, or use --ports auto (it is %s's port %d)", h, h, nd.name, c)
			return nil, errors.New("port taken")
		}
	}
	logPath := filepath.Join(s.f.Dir, nd.log)
	var initOut []byte
	for _, argv := range nd.init {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir, cmd.Env = nd.dir, nd.environ()
		out, err := cmd.CombinedOutput()
		initOut = append(initOut, out...)
		if err != nil {
			p.State, p.Check = health.Failed, "before start: "+proc.ArgvString(argv)
			p.Expected, p.Actual = "exit 0", err.Error()
			p.LogTail = docker.TailLines(out, logLines)
			p.Fix = "the step that prepares " + nd.name + " failed; its output says why"
			return nil, err
		}
	}
	pr, err := proc.StartRecorded(nd.dir, nd.argv, nd.env, logPath, filepath.Join(s.f.Dir, nd.exit))
	if err != nil {
		p.State, p.Check, p.Actual = health.Failed, "start "+nd.argv[0], err.Error()
		p.Fix = "the command couldn't start; check that " + nd.argv[0] + " exists and is on PATH"
		return nil, err
	}
	if len(initOut) > 0 {
		if f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "envstack: before start:\n%s", initOut)
			f.Close()
		}
	}
	setNative(s.state, &instance.ServiceState{Name: nd.name, Pid: pr.Pid, Ident: pr.Ident, Log: nd.log, Exit: nd.exit, Spec: nd.key})
	if err := s.inst.SaveState(s.state); err != nil {
		s.warn(nd.name, "couldn't save the instance state: "+err.Error(), "")
	}
	return pr, nil
}

// waitNative waits for one long-running dependency's ready check, then
// runs its setup commands.
func (s *starter) waitNative(ctx context.Context, nd *nativeDep, pr *proc.Proc, exited <-chan struct{}, p *health.Part, t time.Time) {
	if p.State == health.Failed {
		return
	}
	probe, checkable, err := nd.probe(s.wait)
	if err != nil {
		p.State, p.Check, p.Actual = health.Failed, "ready check", err.Error()
		p.Fix = "fix the ready: check in " + nd.name + "'s native: block"
		return
	}
	if !checkable {
		// Nothing to check: running a moment later is the best sign.
		select {
		case <-exited:
		case <-time.After(time.Second):
		}
		if pr == nil || pr.ExitCode() < 0 {
			p.State, p.ReadyMS = health.Running, health.MS(time.Since(t))
			s.warn(nd.name, nd.name+" publishes no port and has no ready: check, so Envstack treats it as ready once it runs",
				"add ready: to "+nd.name+"'s native: block, like ready: { command: [pg_isready, -p, \"${port.5432}\"] }")
			return
		}
	} else {
		p.Check = probe.Describe()
		r := health.Wait(ctx, probe, exited)
		if r.Ready {
			p.Check = ""
			// A process kept from the last up already ran its setup.
			if pr != nil && !s.nativeSetup(ctx, nd, p) {
				return
			}
			p.State, p.ReadyMS = health.Healthy, health.MS(time.Since(t))
			return
		}
		p.Actual, p.Expected = r.Actual, probe.Expected()
		if ctx.Err() != nil {
			p.Actual = "envstack " + s.command() + " was interrupted"
		}
	}
	p.State = health.Failed
	p.LogTail = docker.Tail(filepath.Join(s.f.Dir, nd.log), logLines)
	if pr != nil && pr.ExitCode() >= 0 {
		p.ExitCode = intp(pr.ExitCode())
		p.Actual = fmt.Sprintf("exited with code %d before it was ready", pr.ExitCode())
		p.Fix = nd.name + " stopped on its own; the log tail says why"
		if lt := strings.ToLower(strings.Join(p.LogTail, "\n")); strings.Contains(lt, "address already in use") {
			p.Fix = nd.name + "'s port is taken; run envstack down, stop what holds it, or use --ports auto"
		}
		return
	}
	p.Fix = fmt.Sprintf("%s didn't pass %s within %s; check that its native: run command listens on ${port.N} and read the log tail", nd.name, p.Check, probe.Timeout)
}

// nativeSetup runs a dependency's setup commands, in order.
func (s *starter) nativeSetup(ctx context.Context, nd *nativeDep, p *health.Part) bool {
	for i, c := range nd.spec.Setup {
		argv, err := expandArgv(c, nd.vars)
		if err != nil {
			p.State, p.Check, p.Actual = health.Failed, fmt.Sprintf("setup %d", i+1), err.Error()
			p.Fix = "fix setup in " + nd.name + "'s native: block"
			return false
		}
		cctx, cancel := context.WithTimeout(ctx, s.wait)
		cmd := exec.CommandContext(cctx, argv[0], argv[1:]...)
		cmd.Dir, cmd.Env = nd.dir, nd.environ()
		out, err := cmd.CombinedOutput()
		cancel()
		if f, ferr := os.OpenFile(filepath.Join(s.f.Dir, nd.log), os.O_APPEND|os.O_WRONLY, 0o644); ferr == nil {
			fmt.Fprintf(f, "envstack: setup %d: %s\n%s", i+1, proc.ArgvString(argv), out)
			f.Close()
		}
		if err != nil {
			p.State, p.Check = health.Failed, "setup: "+proc.ArgvString(argv)
			p.Expected, p.Actual = "exit 0", err.Error()
			p.LogTail = docker.TailLines(out, logLines)
			p.Fix = "setup step " + strconv.Itoa(i+1) + " of " + nd.name + " failed; its output says why"
			return false
		}
	}
	return true
}

// runNative resolves and starts the dependencies as local processes.
func (s *starter) runNative(ctx context.Context, deps []string, ports *portMemo, old *instance.State) (bool, error) {
	taken := append([]int{}, ports.given...)
	for _, sv := range s.f.Services {
		if sv.Port != 0 {
			taken = append(taken, sv.Port)
		}
	}
	nds, err := s.nativeDeps(ctx, deps, taken, old)
	if err != nil {
		return false, err
	}
	savePorts(s.state, nds)
	if err := s.inst.SaveState(s.state); err != nil {
		return false, err
	}
	return s.startNativeDeps(ctx, nds, old), nil
}

// nativePublished is the PublishedPort a plan asks for, from the ports
// the native driver gave each dependency.
func nativePublished(st *instance.State) func(string, int) (int, bool) {
	return func(dep string, container int) (int, bool) {
		h, ok := st.Published[dep][strconv.Itoa(container)]
		return h, ok
	}
}

// savePorts keeps each dependency's host ports in the state.
func savePorts(st *instance.State, nds []*nativeDep) {
	for _, nd := range nds {
		if len(nd.ports) == 0 {
			continue
		}
		if st.Published == nil {
			st.Published = map[string]map[string]int{}
		}
		m := map[string]int{}
		for c, h := range nd.ports {
			m[strconv.Itoa(c)] = h
		}
		st.Published[nd.name] = m
	}
}

// stopNative stops the native processes of an earlier up that this one
// doesn't keep, and returns the names it stopped.
func stopNative(procs []*instance.ServiceState, keep map[string]bool) []string {
	var out []string
	for _, n := range procs {
		if keep[n.Name] {
			continue
		}
		if proc.Stop(n.Pid, n.Ident, 10*time.Second) {
			out = append(out, n.Name)
		}
	}
	return out
}

// nativePart reports one native dependency as it is now, from its saved
// process: running, or exited with its code and last log lines. wantDone
// is a one-shot, for which exit code 0 is success.
func nativePart(dir string, n *instance.ServiceState, wantDone bool, tail int) *health.Part {
	p := &health.Part{Name: n.Name, Mode: stackfile.Real, State: health.Running}
	if proc.Running(n.Pid, n.Ident) {
		return p
	}
	code, ok := proc.ReadExit(filepath.Join(dir, n.Exit))
	switch {
	case ok && code == 0 && wantDone:
		p.State, p.ExitCode = health.Completed, intp(0)
		return p
	case ok:
		p.State, p.ExitCode, p.Check, p.Expected = health.Failed, intp(code), "keeps running", "running"
		p.Actual = fmt.Sprintf("exited with code %d", code)
	default:
		p.State, p.Check, p.Expected = health.Failed, "keeps running", "running"
		p.Actual = fmt.Sprintf("pid %d has stopped, with no exit code: it was killed by a signal", n.Pid)
	}
	p.LogTail = docker.Tail(filepath.Join(dir, n.Log), tail)
	p.Fix = n.Name + " stopped; read its log tail, then envstack up starts it again"
	return p
}

func nativeCount(n int) string {
	if n == 1 {
		return "1 native dependency"
	}
	return fmt.Sprintf("%d native dependencies", n)
}

// nativeNow reports one native dependency as it is now: its process,
// then its ready check again while it runs.
func (s *starter) nativeNow(ctx context.Context, n *instance.ServiceState) *health.Part {
	d := s.f.Dependencies[n.Name]
	wantDone := d != nil && d.Wait == "completed"
	p := nativePart(s.f.Dir, n, wantDone, logLines)
	if p.State != health.Running || d == nil || d.Native == nil || wantDone {
		if p.State == health.Failed {
			p.Fix = n.Name + " stopped; read its log tail, then envstack up --instance " + s.state.Instance + " starts it again"
		}
		return p
	}
	nd := &nativeDep{name: n.Name, spec: d.Native, ports: allPorts(s.state)[n.Name]}
	if err := nd.resolve(s.f, s.inst, allPorts(s.state)); err != nil {
		p.State, p.Check, p.Actual, p.Fix = health.Failed, "ready check", err.Error(), "fix "+n.Name+"'s native: block"
		return p
	}
	probe, ok, err := nd.probe(recheckTimeout)
	if err != nil || !ok {
		return p
	}
	r := health.Wait(ctx, probe, nil)
	if r.Ready {
		p.State, p.ReadyMS = health.Healthy, health.MS(r.Took)
		return p
	}
	p.State, p.Check, p.Expected, p.Actual = health.Failed, probe.Describe(), probe.Expected(), r.Actual
	p.LogTail = docker.Tail(filepath.Join(s.f.Dir, n.Log), logLines)
	p.Fix = fmt.Sprintf("%s is running but failed %s; read its log tail, then envstack up --instance %s starts it again", n.Name, p.Check, s.state.Instance)
	return p
}

// allPorts is every dependency's host ports from the state, by name.
func allPorts(st *instance.State) map[string]map[int]int {
	out := map[string]map[int]int{}
	for dep, m := range st.Published {
		out[dep] = map[int]int{}
		for c, h := range m {
			if ci, err := strconv.Atoi(c); err == nil {
				out[dep][ci] = h
			}
		}
	}
	return out
}

// recipeSpec turns a native block that names a recipe into one with the
// recipe's command, env, ready check and setup, the block's own env,
// ready and setup taking over or adding to them. Where the tools came
// from goes in the report.
func (s *starter) recipeSpec(ctx context.Context, name string, user *stackfile.Native) (*stackfile.Native, error) {
	env := map[string]string{}
	for k, v := range user.Env {
		env[k] = fmt.Sprint(v)
	}
	plan, err := recipe.Build(ctx, user.Recipe, recipe.Opts{Part: name, Ports: s.f.DepPorts(name), Env: env, Dir: user.Dir,
		Progress: func(m string) { s.a.waiting("%s", m) }})
	if err != nil {
		var te *recipe.ToolError
		if errors.As(err, &te) {
			return nil, &cliError{Code: exitToolMissing, Message: fmt.Sprintf("the %s recipe for %s: %s", user.Recipe, name, err), Fix: te.Install}
		}
		if ce, ok := recipe.IsChecksum(err); ok {
			return nil, &cliError{Code: exitToolMissing, Message: fmt.Sprintf("the %s recipe for %s: %s", user.Recipe, name, ce),
				Fix: "run envstack up again to fetch it afresh; if it fails again, check ENVSTACK_FETCH_MIRROR and any proxy between you and the release"}
		}
		return nil, &cliError{Code: exitToolMissing, Message: fmt.Sprintf("the %s recipe for %s: %s", user.Recipe, name, err),
			Fix: "check the network, or set ENVSTACK_FETCH_MIRROR to a mirror that has the file"}
	}
	for _, g := range plan.Got {
		if g.Source == "fetched" {
			s.a.progress("fetched %s %s in %s", g.Tool, g.Version, time.Duration(*g.FetchMS)*time.Millisecond)
		}
	}
	if s.report.Driver != nil {
		s.report.Driver.Tools = append(s.report.Driver.Tools, plan.Got...)
	}
	n := *plan.Native
	n.Recipe, n.Dir = user.Recipe, user.Dir
	n.Env = map[string]any{}
	for k, v := range plan.Native.Env {
		n.Env[k] = v
	}
	for k, v := range user.Env {
		n.Env[k] = v
	}
	if user.Ready != nil {
		n.Ready = user.Ready
	}
	n.Setup = append(append([]stackfile.StrList{}, plan.Native.Setup...), user.Setup...)
	return &n, nil
}

// nativeReady is the warning that a dependency has no compose healthcheck,
// for one whose native block has its own ready: check or a recipe that
// brings one: under the native driver it doesn't apply.
func nativeReady(f *stackfile.File, w stackfile.Problem) bool {
	n, ok := strings.CutPrefix(w.Path, "$.dependencies.")
	d := f.Dependencies[n]
	return ok && d != nil && d.Native != nil && (d.Native.Ready != nil || d.Native.Recipe != "") &&
		strings.Contains(w.Message, " has no healthcheck in ")
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// target is the stack file and instance a command works on. The stack
// file may be missing for down, status and logs: the instance's saved
// state is enough.
type target struct {
	f     *stackfile.File // nil when the stack file can't be read
	dir   string
	inst  *instance.Instance
	state *instance.State
}

func (a *app) target(file, name string, needFile bool) (*target, error) {
	name, err := instanceName(name, file)
	if err != nil {
		return nil, err
	}
	t := &target{}
	f, err := stackfile.Load(file)
	if err != nil {
		var nf *stackfile.NotFoundError
		if needFile || !errors.As(err, &nf) {
			return nil, err
		}
		dir, aerr := filepath.Abs(filepath.Dir(file))
		if aerr != nil {
			return nil, aerr
		}
		t.dir = dir
	} else {
		t.f, t.dir = f, f.Dir
	}
	t.inst = instance.New(t.dir, name)
	if t.state, err = t.inst.LoadState(); err != nil {
		return nil, err
	}
	return t, nil
}

// project is the instance's Compose project, from its saved state when
// there is one, so down stops what up started even if the stack file
// changed since.
func (t *target) project() *compose.Project {
	if t.state != nil {
		if len(t.state.Compose) == 0 {
			return nil
		}
		return &compose.Project{Name: t.state.Project, Dir: t.dir, Files: t.state.Compose, Override: t.state.Override}
	}
	if t.f != nil && !t.f.Generated() && len(t.f.Compose) > 0 {
		return &compose.Project{Name: t.f.Name + "-" + t.inst.Name, Dir: t.dir, Files: t.f.Compose}
	}
	if t.f != nil && t.f.Generated() {
		if _, err := os.Stat(t.f.GeneratedPath()); err == nil {
			return &compose.Project{Name: t.f.Name + "-" + t.inst.Name, Dir: t.dir, Files: []string{stackfile.GeneratedFile}}
		}
	}
	return nil
}

func (a *app) down(args []string) error {
	fs := newFlags("down")
	file := fs.String("file", defaultFile(), "the stack file")
	name := fs.String("instance", defaultInstance(), "the instance to take down")
	keep := fs.Bool("keep-data", false, "keep the dependencies' volumes, so the data is still there on the next up")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("down takes flags only; run envstack down -h", "down doesn't take %q", pos[0])
	}
	t, err := a.target(*file, *name, false)
	if err != nil {
		return err
	}
	*name = t.inst.Name
	doc := struct {
		Instance string   `json:"instance"`
		Stopped  []string `json:"stopped_services"`
		// StoppedDeps are the native driver's dependency processes.
		StoppedDeps []string `json:"stopped_dependencies,omitempty"`
		Compose     string   `json:"compose"` // removed, not running or skipped
		Project     string   `json:"project,omitempty"`
		KeptData    bool     `json:"kept_data"`
	}{Instance: *name, Stopped: []string{}, KeptData: *keep, Compose: "skipped"}
	p := t.project()
	if t.state == nil {
		// Nothing was started here, as far as Envstack knows. A Compose
		// project of the same name may be someone's own, so it is left
		// alone (down would remove its volumes), and no folder is made.
		hint := ""
		if p != nil {
			doc.Project = p.Name
			hint = " If containers from Compose project " + p.Name + " are left over, docker compose -p " + p.Name + " down removes them."
		}
		return a.result(doc, func(w io.Writer) { fmt.Fprintf(w, "Instance %s isn't up; nothing to stop.%s\n", *name, hint) })
	}
	unlock, err := t.inst.Lock(lockWait, lockHolder())
	if err != nil {
		return lockError(err)
	}
	defer unlock()
	for _, s := range t.state.Services {
		if proc.Stop(s.Pid, s.Ident, 5*time.Second) {
			doc.Stopped = append(doc.Stopped, s.Name)
			a.progress("stopped %s (pid %d)", s.Name, s.Pid)
		}
	}
	for _, n := range t.state.Native {
		if proc.Stop(n.Pid, n.Ident, 10*time.Second) {
			doc.StoppedDeps = append(doc.StoppedDeps, n.Name)
			a.progress("stopped %s (pid %d)", n.Name, n.Pid)
		}
	}
	if p != nil {
		doc.Project = p.Name
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if !daemonAnswers(ctx) {
			doc.Compose = "not running"
		} else {
			if err := p.Down(ctx, *keep); err != nil {
				return &cliError{Code: exitUnhealthy, Message: err.Error(),
					Fix: "run docker compose -p " + p.Name + " down by hand; the host services are already stopped"}
			}
			doc.Compose = "removed"
		}
	}
	if err := t.inst.ClearState(); err != nil {
		return err
	}
	if err := t.inst.Remove("vars.env"); err != nil {
		return err
	}
	if !*keep {
		// The Postgres copies went with the volumes, and so did the
		// records the factory state names.
		if err := points.RemoveAll(t.inst.Path()); err != nil {
			return err
		}
		if err := t.inst.Remove(recordsFile); err != nil {
			return err
		}
		if err := t.inst.Remove(datasetFile); err != nil {
			return err
		}
		// The native driver's data, like a volume.
		if err := os.RemoveAll(t.inst.Path("data")); err != nil {
			return err
		}
	}
	return a.result(doc, func(w io.Writer) {
		if t.state.Driver == driverNative {
			fmt.Fprintf(w, "%sInstance %s is down: %s and %s stopped.", term.For(w).Mark("done"), *name, plural(len(doc.Stopped), "service"), nativeCount(len(doc.StoppedDeps)))
		} else {
			fmt.Fprintf(w, "%sInstance %s is down: %s stopped, Compose project %s.", term.For(w).Mark("done"), *name, plural(len(doc.Stopped), "service"), doc.Compose)
		}
		if *keep {
			fmt.Fprint(w, " Volumes and saved points kept.")
		}
		fmt.Fprintln(w)
	})
}

// daemonAnswers reports whether docker answers, without starting it:
// with no daemon there is nothing of the instance's left to stop.
func daemonAnswers(ctx context.Context) bool {
	return docker.Answers(ctx)
}

type statusDoc struct {
	Stack        string         `json:"stack,omitempty"`
	Instance     string         `json:"instance"`
	Running      bool           `json:"running"`
	Started      *time.Time     `json:"started,omitempty"`
	Dependencies []*health.Part `json:"dependencies"`
	Services     []*health.Part `json:"services"`
	Next         string         `json:"next"`
	// Instances lists every instance of this stack file, this one too.
	Instances []*instanceDoc `json:"instances"`
}

// instanceDoc is one line of status's list of instances.
type instanceDoc struct {
	Name    string            `json:"name"`
	Running bool              `json:"running"`
	Ports   bool              `json:"auto_ports,omitempty"`
	URLs    map[string]string `json:"urls,omitempty"`
}

// instances checks every instance with a saved state beside the stack file.
// The current instance's check is passed in, so it runs once.
func (t *target) instances(curRunning bool) ([]*instanceDoc, error) {
	names, err := instance.List(t.dir)
	if err != nil {
		return nil, err
	}
	out := []*instanceDoc{}
	for _, n := range names {
		if n == t.inst.Name {
			if t.state != nil {
				out = append(out, &instanceDoc{Name: n, Running: curRunning, Ports: t.state.AutoPorts, URLs: t.state.URLs})
			}
			continue
		}
		o := &target{f: t.f, dir: t.dir, inst: instance.New(t.dir, n)}
		if o.state, err = o.inst.LoadState(); err != nil || o.state == nil {
			continue
		}
		_, _, all := o.check()
		out = append(out, &instanceDoc{Name: n, Running: all, Ports: o.state.AutoPorts, URLs: o.state.URLs})
	}
	return out, nil
}

func (a *app) status(args []string) error {
	fs := newFlags("status")
	file := fs.String("file", defaultFile(), "the stack file")
	name := fs.String("instance", defaultInstance(), "the instance")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("status takes flags only; run envstack status -h", "status doesn't take %q", pos[0])
	}
	t, err := a.target(*file, *name, false)
	if err != nil {
		return err
	}
	*name = t.inst.Name
	doc := &statusDoc{Instance: *name, Dependencies: []*health.Part{}, Services: []*health.Part{}}
	if t.f != nil {
		doc.Stack = t.f.Name
	}
	var all bool
	if t.state != nil {
		doc.Dependencies, doc.Services, all = t.check()
	}
	if doc.Instances, err = t.instances(all); err != nil {
		return err
	}
	printOthers := func(w io.Writer) {
		var others []string
		for _, o := range doc.Instances {
			if o.Name == *name {
				continue
			}
			st := "stopped"
			if o.Running {
				st = "up"
			}
			others = append(others, o.Name+" ("+st+")")
		}
		if len(others) > 0 {
			fmt.Fprintf(w, "Other instances: %s.\n", strings.Join(others, ", "))
		}
	}
	if t.state == nil {
		doc.Next = "envstack up --instance " + *name
		return a.result(doc, func(w io.Writer) {
			fmt.Fprintf(w, "Instance %s isn't up. Start it with %s.\n", *name, doc.Next)
			printOthers(w)
		})
	}
	st := t.state
	doc.Stack, doc.Started = st.Stack, &st.Started
	doc.Running = all
	doc.Next = "envstack down --instance " + *name
	if !all {
		doc.Next = "envstack up --instance " + *name + " (it starts what stopped)"
	}
	return a.result(doc, func(w io.Writer) {
		state := "up"
		if !all {
			state = "partly up"
		}
		fmt.Fprintf(w, "Instance %s of %s is %s (started %s).\n", *name, st.Stack, state, st.Started.Local().Format(time.Kitchen))
		for _, p := range append(append([]*health.Part{}, doc.Dependencies...), doc.Services...) {
			fmt.Fprintf(w, "  %-14s %-10s %s\n", p.Name, p.State, p.URL)
		}
		printOthers(w)
		fmt.Fprintf(w, "Next: %s\n", doc.Next)
	})
}

func (a *app) logs(args []string) error {
	fs := newFlags("logs")
	file := fs.String("file", defaultFile(), "the stack file")
	name := fs.String("instance", defaultInstance(), "the instance")
	tail := fs.Int("tail", 100, "how many of the last lines to print")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("name one part: envstack logs NAME [--tail N]; envstack status lists the parts", "logs takes one part name")
	}
	if *tail < 1 {
		return badInput("use a --tail of 1 or more", "--tail %d isn't a line count", *tail)
	}
	part := pos[0]
	t, err := a.target(*file, *name, false)
	if err != nil {
		return err
	}
	*name = t.inst.Name
	doc := struct {
		Name  string   `json:"name"`
		Kind  string   `json:"kind"` // service (a host process), process (a native dependency) or container
		Lines []string `json:"lines"`
	}{Name: part}
	// A host service's own log file.
	logPath := t.inst.Path("logs", part+".log")
	if t.state != nil {
		if s := t.state.Service(part); s != nil {
			logPath = filepath.Join(t.dir, s.Log)
		}
	}
	mockOf := ""
	if t.state != nil {
		for svc, p := range t.state.Mocks {
			if p == part {
				mockOf = svc
			}
		}
	}
	if t.state != nil {
		for _, n := range t.state.Native {
			if n.Name == part {
				doc.Kind, doc.Lines = "process", docker.Tail(filepath.Join(t.dir, n.Log), *tail)
				return a.result(doc, func(w io.Writer) {
					for _, l := range doc.Lines {
						fmt.Fprintln(w, l)
					}
				})
			}
		}
	}
	isService := mockOf == "" && (t.f != nil && t.f.Services[part] != nil || t.state != nil && t.state.Service(part) != nil)
	if isService {
		if _, err := os.Stat(logPath); err != nil {
			return &cliError{Code: exitBadInput, Message: part + " has no log yet; it hasn't been started on instance " + *name,
				Fix: "run envstack up --instance " + *name}
		}
		doc.Kind, doc.Lines = "service", docker.Tail(logPath, *tail)
	} else {
		p := t.project()
		if mockOf != "" {
			part = mockOf
		}
		known := t.f != nil && t.f.ComposeServices[part] != nil
		if t.state != nil {
			for _, d := range t.state.Deps {
				known = known || d == part
			}
		}
		if p == nil || !known {
			return &cliError{Code: exitBadInput, Message: fmt.Sprintf("no part named %q in this stack", part),
				Fix: "envstack status lists the parts; envstack up --dry-run lists everything the stack file names"}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		lines, err := p.Logs(ctx, part, *tail)
		if err != nil {
			return &cliError{Code: exitUnhealthy, Message: err.Error(), Fix: "envstack status shows whether " + part + " is running"}
		}
		doc.Kind, doc.Lines = "container", lines
	}
	return a.result(doc, func(w io.Writer) {
		for _, l := range doc.Lines {
			fmt.Fprintln(w, l)
		}
	})
}

func jsonBytes(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// check looks at what the instance's saved state says is running: its
// Compose containers and host service processes. all is false when any
// of them stopped or failed.
func (t *target) check() (deps, services []*health.Part, all bool) {
	st := t.state
	deps, services = []*health.Part{}, []*health.Part{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var ps map[string]*compose.Container
	if len(st.Deps) > 0 && daemonAnswers(ctx) {
		ps, _ = t.project().Ps(ctx)
	}
	all = true
	for _, n := range st.Deps {
		p := &health.Part{Name: n, URL: st.URLs[n], State: health.Stopped}
		if part := st.Mocks[n]; part != "" {
			p.Name, p.Mode, p.URL = part, stackfile.Mock, st.URLs[part]
		}
		if c := ps[n]; c != nil {
			switch {
			case c.State == "exited" && c.ExitCode == 0:
				p.State, p.ExitCode = health.Completed, intp(0)
			case c.State == "exited":
				p.State, p.ExitCode = health.Failed, intp(c.ExitCode)
			case c.Health == "healthy":
				p.State = health.Healthy
			case c.Health == "unhealthy":
				p.State = health.Failed
			case c.State == "running":
				p.State = health.Running
			}
		}
		if p.State == health.Stopped || p.State == health.Failed {
			all = false
		}
		deps = append(deps, p)
	}
	for _, n := range st.Native {
		wantDone := t.f != nil && t.f.Dependencies[n.Name] != nil && t.f.Dependencies[n.Name].Wait == "completed"
		p := nativePart(t.dir, n, wantDone, 5)
		p.URL = st.URLs[n.Name]
		if p.State == health.Failed {
			all = false
		}
		deps = append(deps, p)
	}
	for _, s := range st.Services {
		p := &health.Part{Name: s.Name, URL: s.URL, State: health.Stopped}
		if proc.Running(s.Pid, s.Ident) {
			p.State = health.Running
		} else {
			all = false
			p.LogTail = docker.Tail(filepath.Join(t.dir, s.Log), 5)
		}
		services = append(services, p)
	}
	return deps, services, all
}

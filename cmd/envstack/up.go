package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/instance"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// up starts the stack, or with --dry-run checks the stack file and the
// compose files and prints the resolved plan.
func (a *app) up(args []string) error {
	fs := newFlags("up")
	file := fs.String("file", defaultFile(), "the stack file")
	instName := fs.String("instance", defaultInstance(), "the instance name, or auto to name it after the git worktree; each instance gets its own Compose project")
	dry := fs.Bool("dry-run", false, "check the files and print what up would start, without starting anything")
	wait := fs.Duration("wait", 5*time.Minute, "how long Compose may take to make the dependencies ready")
	portsMode := fs.String("ports", "", "fixed keeps the ports the stack and compose files fix; auto gives every part a free port, so instances run side by side (default: what the instance last used, else fixed)")
	driver := fs.String("driver", driverAuto, "how the dependencies run: docker (Compose), native (local processes, from each dependency's native: block) or auto (docker when the daemon answers, else native when every dependency has a native: block)")
	ef := addEnvFlags(fs)
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("up takes flags only; run envstack up -h", "up doesn't take %q", pos[0])
	}
	if *instName, err = instanceName(*instName, *file); err != nil {
		return err
	}
	if *portsMode != "" && *portsMode != "fixed" && *portsMode != "auto" {
		return badInput("use --ports fixed or --ports auto", "--ports %q isn't fixed or auto", *portsMode)
	}
	auto := *portsMode == "auto"
	if *driver != driverDocker && *driver != driverNative && *driver != driverAuto {
		return badInput("use --driver docker, native or auto", "--driver %q isn't docker, native or auto", *driver)
	}
	if *wait <= 0 {
		return badInput("use a positive duration, like --wait 5m", "--wait %s isn't a usable time", *wait)
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	env, err := ef.resolve(f)
	if err != nil {
		return err
	}
	if *portsMode == "" {
		if st, err := instance.New(f.Dir, *instName).LoadState(); err == nil && st != nil && st.AutoPorts {
			auto = true
		}
	}
	if !*dry {
		return a.startStack(f, *instName, *wait, env, auto, *driver)
	}
	p, err := f.Plan(stackfile.PlanOptions{Instance: *instName, FreePort: freePorts(f, nil, nil), Env: env, AutoPorts: auto})
	if err != nil {
		return err
	}
	for _, w := range p.Warnings {
		fmt.Fprintf(a.log, "envstack: warning: %s\n", w)
	}
	var real []string
	mocks := 0
	for _, d := range p.Dependencies {
		switch d.Mode {
		case stackfile.Real:
			real = append(real, d.Name)
		case stackfile.Mock:
			mocks++
		}
	}
	for _, sv := range p.Services {
		if sv.Mode == stackfile.Mock {
			mocks++
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	name, why, err := (&starter{f: f}).pickDriver(ctx, *driver, real, mocks)
	if err != nil {
		return err
	}
	var drv *health.Driver
	if name != "" {
		drv = &health.Driver{Name: name, Reason: why}
	}
	doc := struct {
		DryRun bool           `json:"dry_run"`
		Driver *health.Driver `json:"driver,omitempty"`
		*stackfile.Plan
	}{true, drv, p}
	return a.result(doc, func(w io.Writer) {
		printPlan(w, p)
		if drv != nil {
			fmt.Fprintf(w, "\nDriver: %s (%s)\n", drv.Name, drv.Reason)
		}
	})
}

// freePorts returns a picker that hands out free host ports, never the
// same one twice and never one the stack fixes.
//
// prev are the ports an earlier up of the instance picked, in the order
// the plan asked for them: the Nth call gets the Nth again while it's
// free. reserve are ports never to hand out, such as the ones Compose
// published for the instance last time.
func freePorts(f *stackfile.File, prev, reserve []int) func() (int, error) {
	taken := map[int]bool{}
	for _, p := range append(append([]int{}, prev...), reserve...) {
		taken[p] = true
	}
	call := 0
	fixed := map[int]int{}
	for _, s := range f.Services {
		if s.Port != 0 {
			taken[s.Port] = true
			fixed[s.Port]++
		}
	}
	for _, c := range f.ComposeServices {
		for _, h := range c.Ports {
			taken[h] = true
			fixed[h]++
		}
	}
	for n := range f.Dependencies {
		for _, c := range f.DepPorts(n) {
			if h := f.FixedDepPort(n, c); h != 0 {
				taken[h] = true
				fixed[h]++
			}
		}
	}
	return func() (int, error) {
		if call < len(prev) {
			p := prev[call]
			call++
			if fixed[p] == 0 && portFree(p) {
				return p, nil // still reserved in taken
			}
			delete(taken, p) // its slot is done; free for others now
		}
		for i := 0; i < 50; i++ {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return 0, err
			}
			p := l.Addr().(*net.TCPAddr).Port
			l.Close()
			if !taken[p] {
				taken[p] = true
				return p, nil
			}
		}
		return 0, errors.New("no free port after 50 tries")
	}
}

func printPlan(w io.Writer, p *stackfile.Plan) {
	fmt.Fprintf(w, "Plan for %s, instance %s (Compose project %s, %s mode). Nothing was started.\n", p.Stack, p.Instance, p.Project, p.Mode)
	fmt.Fprintln(w, "\nDependencies, started first:")
	for _, d := range p.Dependencies {
		mode := d.Mode
		if d.Stub != "" {
			mode += " (" + d.Stub + ")"
		}
		line := fmt.Sprintf("  %-14s %-11s wait %-9s", d.Name, mode, d.Wait)
		if d.URL != "" {
			line += "  " + d.URL
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w, "\nServices, in start order:")
	for _, s := range p.Services {
		run := strings.Join(s.Command, " ")
		if s.Build != "" {
			run = "go build " + s.Build
		}
		if s.Mode != stackfile.Real {
			run = s.Mode
			if s.Stub != "" {
				run += " (" + s.Stub + ")"
			}
		}
		fmt.Fprintf(w, "  %d. %-12s %s  (%s)\n", s.Step, s.Name, s.URL, run)
		if len(s.Unset) > 0 {
			fmt.Fprintf(w, "     left out, pointing at parts that don't run: %s\n", strings.Join(s.Unset, ", "))
		}
		if len(s.Needs) > 0 {
			fmt.Fprintf(w, "     needs %s\n", strings.Join(s.Needs, ", "))
		}
		keys := make([]string, 0, len(s.Env))
		for k := range s.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "     %s=%s\n", k, s.Env[k])
		}
	}
	if len(p.Surfaces) > 0 {
		fmt.Fprintln(w, "\nSurfaces:")
		for _, s := range p.Surfaces {
			fmt.Fprintf(w, "  %-14s %s (%s)\n", s.Name, s.URL, plural(len(s.Checks), "check"))
		}
	}
	if e := p.Environment; e != nil && len(e.NotNeeded) > 0 {
		fmt.Fprintf(w, "\nNot started (%s): %s\n", e.Source, strings.Join(e.NotNeeded, ", "))
	}
	if len(p.Outputs) > 0 {
		fmt.Fprintln(w, "\nOutputs:")
		keys := make([]string, 0, len(p.Outputs))
		for k := range p.Outputs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "  %s=%s\n", k, p.Outputs[k])
		}
	}
}

// stackError turns the stack file package's errors into the CLI's.
func stackError(err error) *cliError {
	var se *stackfile.Error
	if errors.As(err, &se) {
		first := se.Problems[0]
		msg := fmt.Sprintf("%s has a problem: %s", first.File, first.Message)
		if n := len(se.Problems); n > 1 {
			msg = fmt.Sprintf("%s has %d problems; the first: %s", first.File, n, first.Message)
		}
		if first.Line > 0 {
			msg += fmt.Sprintf(" (line %d)", first.Line)
		}
		return &cliError{Code: exitBadInput, Message: msg, Fix: first.Fix, Problems: se.Problems}
	}
	var nf *stackfile.NotFoundError
	if errors.As(err, &nf) {
		return &cliError{Code: exitBadInput, Message: nf.Error(),
			Fix: "run envstack in the folder with " + stackfile.DefaultName + ", or pass --file PATH; envstack schema stack shows what goes in it"}
	}
	var me *stackfile.MissingEnvError
	if errors.As(err, &me) {
		return &cliError{Code: exitBadInput, Message: me.Error(),
			Fix: "set " + me.Name + ", or give it a default in the stack file: ${env." + me.Name + ":-value}"}
	}
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// portFree reports whether nothing listens on 127.0.0.1:p.
func portFree(p int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

var reInstance = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// up starts the stack, or with --dry-run checks the stack file and the
// compose files and prints the resolved plan.
func (a *app) up(args []string) error {
	fs := newFlags("up")
	file := fs.String("file", stackfile.DefaultName, "the stack file")
	instance := fs.String("instance", "main", "the instance name; each instance gets its own Compose project")
	dry := fs.Bool("dry-run", false, "check the files and print what up would start, without starting anything")
	wait := fs.Duration("wait", 5*time.Minute, "how long Compose may take to make the dependencies ready")
	ef := addEnvFlags(fs)
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("up takes flags only; run envstack up -h", "up doesn't take %q", pos[0])
	}
	if !reInstance.MatchString(*instance) {
		return badInput("use lower case letters, digits and -, starting with a letter, 31 at most", "instance %q isn't a usable name", *instance)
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
	if !*dry {
		return a.startStack(f, *instance, *wait, env)
	}
	p, err := f.Plan(stackfile.PlanOptions{Instance: *instance, FreePort: freePorts(f), Env: env})
	if err != nil {
		return err
	}
	for _, w := range p.Warnings {
		fmt.Fprintf(a.log, "envstack: warning: %s\n", w)
	}
	doc := struct {
		DryRun bool `json:"dry_run"`
		*stackfile.Plan
	}{true, p}
	return a.result(doc, func(w io.Writer) { printPlan(w, p) })
}

// freePorts returns a picker that hands out free host ports, never the
// same one twice and never one the stack fixes.
func freePorts(f *stackfile.File) func() (int, error) {
	taken := map[int]bool{}
	for _, s := range f.Services {
		if s.Port != 0 {
			taken[s.Port] = true
		}
	}
	for _, c := range f.ComposeServices {
		for _, h := range c.Ports {
			taken[h] = true
		}
	}
	for n := range f.Dependencies {
		for _, c := range f.DepPorts(n) {
			if h := f.FixedDepPort(n, c); h != 0 {
				taken[h] = true
			}
		}
	}
	return func() (int, error) {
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

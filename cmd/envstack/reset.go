package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/points"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// storesOf lists the instance's data stores, with their real addresses.
func storesOf(real *stackfile.Plan) []points.Store {
	var out []points.Store
	for _, d := range real.Dependencies {
		if (d.Mode == stackfile.Real || d.Mode == stackfile.Mock) && d.URL != "" {
			out = append(out, points.Store{Name: d.Name, Mode: d.Mode, URL: d.URL})
		}
	}
	for _, sv := range real.Services {
		if sv.Mode == stackfile.Mock && sv.URL != "" {
			out = append(out, points.Store{Name: sv.Name, Mode: sv.Mode, URL: sv.URL})
		}
	}
	return out
}

// savePoint saves the reset point the first time the instance is healthy
// after setup, so reset has somewhere to go back to. A point already
// saved, as after down --keep-data, is kept. It reports whether it
// closed any connection.
func (s *starter) savePoint(ctx context.Context, real *stackfile.Plan) bool {
	dir := s.inst.Path()
	if points.Exists(dir, points.Default) {
		return false
	}
	r, err := points.Save(ctx, dir, points.Default, storesOf(real))
	if err != nil {
		s.warn("", "couldn't save the reset point: "+err.Error(), "run envstack data snapshot reset once the stack is up")
		return false
	}
	s.report.Reset = r
	if r.Failed() {
		s.warn("", "the reset point wasn't saved, so envstack reset won't work yet",
			"fix what the reset section says, then run envstack data snapshot reset")
	} else {
		// The same data is the base a dataset load starts from. Both
		// points clear Aerospike and Pulsar on a restore.
		if b, err := points.Save(ctx, dir, basePoint, storesOf(real)); err != nil || b.Failed() {
			s.warn("", "couldn't save the base point, so the first envstack data load saves the data as it is then", "")
		} else {
			_ = savePointExtras(s.inst, basePoint, true)
		}
		_ = savePointExtras(s.inst, points.Default, true)
	}
	for _, st := range r.Stores {
		if st.ClosedConnections > 0 {
			return true
		}
	}
	return false
}

func (a *app) reset(args []string) error {
	return a.point("reset", "restore", points.Default, args)
}

// data runs data snapshot NAME, data restore NAME and the store commands;
// the rest of data comes with factories and datasets.
func (a *app) data(args []string) error {
	if len(args) == 0 {
		return badInput("run envstack data snapshot NAME or envstack data restore NAME", "data needs a subcommand")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "snapshot", "restore":
	case "stores", "schema", "insert", "clear":
		return a.storeCmd(sub, rest)
	case "make":
		return a.makeCmd(rest)
	case "factories":
		return a.factoriesCmd(rest)
	case "load":
		return a.loadCmd(rest)
	case "datasets":
		return a.datasetsCmd(rest)
	case "infer", "lint":
		ticket := "HONEY-208 (infer and lint)"
		return &cliError{Code: exitBadInput, Message: "envstack data " + sub + " isn't built yet; it comes in " + ticket,
			Fix: "for now envstack data make FACTORY makes records one factory at a time"}
	default:
		return badInput("run envstack data stores, schema, insert, clear, factories, make, datasets, load, snapshot or restore", "unknown data subcommand %q", sub)
	}
	var name string
	var flagsOnly []string
	for _, x := range rest {
		if name == "" && len(x) > 0 && x[0] != '-' && (len(flagsOnly) == 0 || !needsValue(flagsOnly[len(flagsOnly)-1])) {
			name = x
			continue
		}
		flagsOnly = append(flagsOnly, x)
	}
	if name == "" {
		return badInput("name the point: envstack data "+sub+" NAME", "data %s needs a point name", sub)
	}
	if err := points.Valid(name); err != nil {
		return badInput("pick a name like after_login", "%v", err)
	}
	if sub == "snapshot" && name == basePoint {
		return badInput("pick another name; envstack data load starts from point base, which up saves", "point base is the data up started with and can't be saved over")
	}
	return a.point("data "+sub, sub, name, flagsOnly)
}

// needsValue reports whether a flag takes the next argument as its value.
func needsValue(f string) bool {
	switch f {
	case "--file", "-file", "--instance", "-instance":
		return true
	}
	return false
}

// point saves or restores one point, then checks every service and
// surface again, restarting nothing.
func (a *app) point(cmd, action, name string, args []string) error {
	ctx, stop := signalContext()
	defer stop()
	c, pos, err := a.attach(ctx, cmd, args)
	if err != nil {
		return err
	}
	defer c.unlock()
	if len(pos) > 0 {
		return badInput("run envstack "+cmd+" -h", "%s doesn't take %q", cmd, pos[0])
	}
	s := c.s
	if s.depsOK() {
		var r *health.Reset
		if action == "snapshot" {
			r, err = points.Save(ctx, s.inst.Path(), name, storesOf(c.real))
		} else {
			r, err = points.Restore(ctx, s.inst.Path(), name, storesOf(c.real))
		}
		var missing *points.MissingError
		if errors.As(err, &missing) {
			fix := "run envstack data snapshot " + name + " first; envstack data snapshot NAME saves a point"
			if name == points.Default {
				fix = "run envstack data snapshot reset to save the stack as it is now, or envstack down and up to start fresh"
			}
			return &cliError{Code: exitBadInput, Message: "instance " + s.inst.Name + " has no point " + name, Fix: fix}
		}
		if err != nil {
			return err
		}
		if err == nil && action == "restore" && !r.Failed() {
			err = rewriteStores(ctx, components(c.real), s.inst.Path(), name, r)
			if err == nil {
				// The records kept by name are the point's, not the ones
				// made since.
				err = restoreState(s.inst, name)
			}
		}
		if err == nil && action == "snapshot" && !r.Failed() {
			err = savePointExtras(s.inst, name, false)
		}
		if err != nil {
			return err
		}
		s.report.Reset = r
	} else {
		s.warn("", "nothing was "+map[string]string{"snapshot": "saved", "restore": "restored"}[action]+", because "+s.firstFailed()+" isn't healthy",
			"fix "+s.firstFailed()+" first; the report says how")
	}
	// Services may need a moment to open new connections.
	s.surfaceWait = 10 * time.Second
	t := time.Now()
	for i, sv := range c.real.Services {
		s.report.Services = append(s.report.Services, s.serviceCheck(ctx, sv, c.shown.Services[i]))
	}
	s.times.ServicesMS = time.Since(t).Milliseconds()
	return s.finish(ctx, c.shown, c.real)
}

func printReset(w io.Writer, r *health.Reset) {
	if r == nil {
		return
	}
	ts := term.For(w)
	fmt.Fprintf(w, "\n%s %s in %s:\n", ts.Bold("Point "+r.Point), r.Action, (time.Duration(r.TookMS) * time.Millisecond).Round(10*time.Millisecond))
	for _, st := range r.Stores {
		line := fmt.Sprintf("  %s%-14s %s %s", ts.Mark(st.State), st.Name, ts.State(fmt.Sprintf("%-10s", st.State)), st.Kind)
		if len(st.Databases) > 0 {
			line += fmt.Sprintf(", %s", plural(len(st.Databases), "database"))
		}
		if st.Keys != nil {
			line += fmt.Sprintf(", %s", plural(*st.Keys, "key"))
		}
		if st.ClosedConnections > 0 {
			line += fmt.Sprintf(", closed %s", plural(st.ClosedConnections, "connection"))
		}
		fmt.Fprintln(w, line)
		if st.State != "saved" && st.State != "restored" && st.Detail != "" {
			fmt.Fprintf(w, "    %s\n", st.Detail)
		}
		if st.Fix != "" {
			fmt.Fprintf(w, "    fix: %s\n", st.Fix)
		}
	}
}

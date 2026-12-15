package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// listFlag is a flag that can be given more than once.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(s string) error { *l = append(*l, s); return nil }

// replayFlags are run's flags for execution replay (HONEY-228).
type replayFlags struct {
	targets  listFlag
	modules  listFlag
	src      listFlag
	entries  listFlag
	maxSteps int
	maxTime  time.Duration
	maxReqs  int
}

func addReplayFlags(fs *flag.FlagSet) *replayFlags {
	rf := &replayFlags{}
	fs.Var(&rf.targets, "replay", "record the Go code a service ran for each step: SERVICE=127.0.0.1:PORT of its headless Delve (repeatable)")
	fs.Var(&rf.modules, "replay-module", "Go module path of the replayed service's code, or SERVICE=MODULE (repeatable)")
	fs.Var(&rf.src, "replay-src", "where the replayed service's source is, when Delve's paths aren't readable here: DIR or SERVICE=DIR")
	fs.Var(&rf.entries, "replay-entry", "also record each call of a service's functions matching a pattern, such as a Pulsar consumer's handler: SERVICE=REGEX (repeatable)")
	fs.IntVar(&rf.maxSteps, "replay-max-steps", replay.DefaultMaxStops, "most steps recorded per request")
	fs.DurationVar(&rf.maxTime, "replay-max-time", replay.DefaultMaxDuration, "most time spent stepping one request")
	fs.IntVar(&rf.maxReqs, "replay-max-requests", replay.DefaultMaxRequests, "most requests recorded per service")
	return rf
}

// perService reads "SERVICE=VALUE" entries, or a bare VALUE for every service.
func perService(list []string, service string) string {
	all := ""
	for _, v := range list {
		if name, val, ok := strings.Cut(v, "="); ok && !strings.Contains(name, "/") {
			if name == service {
				return val
			}
			continue
		}
		all = v
	}
	return all
}

type replaySession struct {
	service string
	rec     *replay.Recorder
}

// start connects to every service before the tests run.
func (rf *replayFlags) start(dir, varsFile string, log io.Writer) ([]replaySession, error) {
	if len(rf.targets) == 0 {
		return nil, nil
	}
	if varsFile == "" {
		if p := plan.VarsFile(dir); fileExists(p) {
			varsFile = p
		}
	}
	mask, err := reportMasker(varsFile)
	if err != nil {
		return nil, err
	}
	var out []replaySession
	fail := func(err error) ([]replaySession, error) {
		for _, s := range out {
			_, _ = s.rec.Stop()
		}
		return nil, err
	}
	seen := map[string]bool{}
	for _, t := range rf.targets {
		service, addr, ok := strings.Cut(t, "=")
		if !ok || service == "" || addr == "" {
			return fail(badInput("give --replay as SERVICE=127.0.0.1:PORT, the address of the service's headless Delve", "--replay %q", t))
		}
		if !validService(service) || seen[service] {
			return fail(badInput("name each replayed service once, with letters, digits, - or _", "--replay service %q", service))
		}
		seen[service] = true
		if err := replay.CheckAddr(addr); err != nil {
			return fail(badInput("run Delve on the loopback: dlv exec --headless --listen=127.0.0.1:2345 --api-version=2 --accept-multiclient --continue BINARY", "--replay %s: %v", service, err))
		}
		module := perService(rf.modules, service)
		if module == "" {
			return fail(badInput("give the service's Go module path, the first line of its go.mod: --replay-module github.com/you/app", "--replay %s has no --replay-module", service))
		}
		rec, err := replay.Start(replay.Options{Service: service, Addr: addr, Module: module, SourceDir: perService(rf.src, service),
			Entry:    entryFor(rf.entries, service),
			MaxStops: rf.maxSteps, MaxDuration: rf.maxTime, MaxRequests: rf.maxReqs, Mask: mask, Log: log})
		if errors.Is(err, replay.ErrEntry) {
			return fail(badInput("give a Go regular expression that matches a function's full name, such as --replay-entry "+service+`='\.handle$'`, "replay %s: %v", service, err))
		}
		if err != nil {
			return fail(&cliError{Code: 2, Message: fmt.Sprintf("replay %s: %v", service, err),
				Fix: "start the service under Delve (built with -gcflags=all=\"-N -l\") with --headless --api-version=2 --accept-multiclient, then run again"})
		}
		out = append(out, replaySession{service, rec})
	}
	return out, nil
}

// entryFor is the --replay-entry pattern for a service. Patterns hold "=",
// so only SERVICE=REGEX is read, with no bare form.
func entryFor(list []string, service string) string {
	for _, v := range list {
		if name, val, ok := strings.Cut(v, "="); ok && name == service {
			return val
		}
	}
	return ""
}

func validService(s string) bool {
	for _, c := range s {
		if !(c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func replayFile(dir, service string) string {
	return filepath.Join(dir, ".proofstack", "replay", service+".json")
}

// finishReplays stops recording, saves each service's replay beside the run
// and links it from the run's steps. Problems come back as notes: a replay
// that went wrong never changes the run's result.
func finishReplays(sessions []replaySession, dir string, rep *run.Report, p *plan.Plan, secrets []string) (files []string, notes []string) {
	// The run's secrets include values the tests captured, which the
	// recorder didn't know while it recorded.
	mask := run.NewMasker(secrets)
	var recs []replay.Recorded
	defer func() {
		// Hops in other services are linked once every replay is in.
		replay.Chains(rep, recs)
	}()
	for _, s := range sessions {
		r, err := s.rec.Stop()
		if err != nil {
			notes = append(notes, fmt.Sprintf("replay %s: %v", s.service, err))
		}
		if r == nil {
			continue
		}
		path := replayFile(dir, s.service)
		rel := filepath.ToSlash(filepath.Join(".proofstack", "replay", s.service+".json"))
		replay.Remask(r, mask)
		refs := replay.Match(r, p, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			notes = append(notes, fmt.Sprintf("replay %s: %v", s.service, err))
			continue
		}
		if err := replay.Write(path, r); err != nil {
			notes = append(notes, fmt.Sprintf("replay %s: %v", s.service, err))
			continue
		}
		if rep != nil {
			replay.Link(rep, refs)
		}
		recs = append(recs, replay.Recorded{File: rel, Replay: r})
		files = append(files, path)
		if len(r.Requests) == 0 {
			notes = append(notes, fmt.Sprintf("replay %s: no requests reached the service while the tests ran", s.service))
		}
		if r.Note != "" {
			notes = append(notes, fmt.Sprintf("replay %s: %s", s.service, r.Note))
		}
	}
	return files, notes
}

// replayCmd is "proofstack replay show": a step's recorded code, for agents
// and people without the evidence page.
func (a *app) replayCmd(args []string) error {
	if len(args) == 0 || args[0] != "show" {
		return badInput("use proofstack replay show [--run RUN.json] DIR STEP", "replay needs a subcommand")
	}
	fs := newFlags("replay show")
	runPath := fs.String("run", "", "the run to read (default DIR/.proofstack/run.json)")
	from := fs.Int("from", 0, "first stop to show")
	limit := fs.Int("limit", 0, "most stops to show (default all)")
	hop := fs.Int("hop", 0, "show hop N of the step's chain, from 1 (default the step's own request)")
	pos, err := a.flags(fs, args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return badInput("give the test folder and a step id: proofstack replay show DIR SC-1.2", "replay show needs DIR and STEP")
	}
	dir, stepID := filepath.Clean(pos[0]), pos[1]
	if *runPath == "" {
		*runPath = runFile(dir)
	}
	var rep run.Report
	if err := readJSONFile(*runPath, run.Schema, &rep); err != nil {
		return err
	}
	var ref *run.ReplayRef
	var found bool
	for _, sc := range rep.Scenarios {
		for _, st := range sc.Steps {
			if st.ID == stepID {
				found, ref = true, st.Replay
			}
		}
	}
	if !found {
		return badInput("give a step id from the run, like SC-1.2", "no step %s in %s", stepID, *runPath)
	}
	if ref == nil {
		return badInput("run with --replay SERVICE=127.0.0.1:PORT so this step's request is recorded", "step %s has no replay in %s", stepID, *runPath)
	}
	file, seq := ref.File, ref.Seq
	if *hop != 0 {
		if *hop < 1 || *hop > len(ref.Chain) {
			if len(ref.Chain) == 0 {
				return badInput("give --hop only for a step whose request reached other services", "step %s has no chain", stepID)
			}
			return badInput(fmt.Sprintf("give --hop from 1 to %d", len(ref.Chain)), "step %s has no hop %d", stepID, *hop)
		}
		file, seq = ref.Chain[*hop-1].File, ref.Chain[*hop-1].Seq
	}
	path := filepath.Join(dir, filepath.FromSlash(file))
	if !strings.HasPrefix(filepath.Clean(path), filepath.Join(dir, ".proofstack")+string(filepath.Separator)) {
		return badInput("keep replay files under DIR/.proofstack", "replay file %q is outside the folder", file)
	}
	r, err := replay.Read(path)
	if err != nil {
		return err
	}
	req := r.Find(seq)
	if req == nil {
		return badInput("run the tests with --replay again", "%s has no request %d", file, seq)
	}
	stops := req.Stops
	if *from > 0 {
		if *from >= len(stops) {
			stops = nil
		} else {
			stops = stops[*from:]
		}
	}
	if *limit > 0 && len(stops) > *limit {
		stops = stops[:*limit]
	}
	shown := *req
	shown.Stops = stops
	files := map[string]*replay.Source{}
	for _, s := range stops {
		if src, ok := r.Sources[s.File]; ok {
			files[s.File] = src
		}
	}
	doc := map[string]any{"step": stepID, "service": r.Service, "module": r.Module, "request": shown,
		"total_stops": len(req.Stops), "sources": files}
	if len(ref.Chain) > 0 {
		doc["chain"], doc["trace_id"] = ref.Chain, ref.TraceID
		if *hop > 0 {
			doc["hop"] = *hop
		}
	}
	return a.result(doc, func(w io.Writer) {
		if len(ref.Chain) > 0 {
			fmt.Fprintf(w, "%s went through %d hops (trace %s):\n", stepID, len(ref.Chain), ref.TraceID)
			for i, h := range ref.Chain {
				mark := " "
				if h.File == file && h.Seq == seq {
					mark = ">"
				}
				fmt.Fprintf(w, "%s %d. %s: %s, %d steps\n", mark, i+1, h.Service, h.Label, h.Stops)
			}
			fmt.Fprintln(w, "  (--hop N shows that hop's code)")
		}
		fmt.Fprintf(w, "%s: %s on %s, %d steps in %d ms", stepID, req.Label(), r.Service, len(req.Stops), req.DurationMs)
		if req.Truncated {
			fmt.Fprintf(w, " (cut short: %s)", req.Note)
		}
		fmt.Fprintln(w)
		tty := isTerminal(w)
		for _, s := range stops {
			code := ""
			if src, ok := r.Sources[s.File]; ok && s.Line >= src.First && s.Line-src.First < len(src.Lines) {
				code = strings.TrimSpace(src.Lines[s.Line-src.First])
			}
			fmt.Fprintf(w, "%4d %s%s %s  %s\n", s.N, strings.Repeat("  ", s.Depth), s.Func, codeLoc(r.Root, s.File, s.Line, tty), code)
			names := make([]string, 0, len(s.Vars))
			for _, v := range s.Vars {
				names = append(names, v.Name+"="+v.Value)
			}
			sort.Strings(names)
			if len(names) > 0 {
				fmt.Fprintf(w, "     %s%s\n", strings.Repeat("  ", s.Depth), strings.Join(names, "  "))
			}
		}
		if len(stops) < len(req.Stops) {
			fmt.Fprintf(w, "showing %d of %d steps; use --from and --limit for more\n", len(stops), len(req.Stops))
		}
	})
}

// codeLoc writes a stop's file and line so a terminal can open it: when the
// file is on this machine, as a path from the current folder (or absolute,
// outside it) that terminals make clickable, and on a terminal also as an
// OSC 8 link that opens the line in an editor (PROOFSTACK_EDITOR: vscode,
// the default, cursor, idea or none). Otherwise as recorded.
func codeLoc(root, file string, line int, tty bool) string {
	text := fmt.Sprintf("%s:%d", file, line)
	if root == "" {
		return text
	}
	abs := filepath.Join(filepath.FromSlash(root), filepath.FromSlash(file))
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		return text
	}
	shown := abs
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			shown = rel
		}
	}
	text = fmt.Sprintf("%s:%d", filepath.ToSlash(shown), line)
	if url := editorURL(os.Getenv("PROOFSTACK_EDITOR"), abs, line); tty && url != "" {
		return "\x1b]8;;" + url + "\x1b\\" + text + "\x1b]8;;\x1b\\"
	}
	return text
}

// editorURL is the link that opens a file at a line in an editor.
func editorURL(editor, abs string, line int) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	switch editor {
	case "", "vscode", "cursor":
		if editor == "" {
			editor = "vscode"
		}
		return fmt.Sprintf("%s://file%s:%d", editor, (&url.URL{Path: p}).EscapedPath(), line)
	case "idea":
		return fmt.Sprintf("idea://open?file=%s&line=%d", url.QueryEscape(abs), line)
	}
	return ""
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

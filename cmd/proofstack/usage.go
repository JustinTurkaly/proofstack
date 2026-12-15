package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/usage"
)

// usageCmd records and reports what PRs cost to build (HONEY-238): the
// agent's model usage from its own session logs, and the PR's billable CI
// minutes. Nothing is estimated; what isn't measured is named as unknown.
func (a *app) usageCmd(args []string) error {
	if len(args) == 0 {
		return badInput("run proofstack usage collect or proofstack usage report", "usage needs collect or report")
	}
	switch args[0] {
	case "collect":
		return a.usageCollect(args[1:])
	case "report":
		return a.usageReport(args[1:])
	}
	return badInput("run proofstack usage collect or proofstack usage report", "unknown usage command %q", args[0])
}

// defaultLogs is where Claude Code keeps its session transcripts.
func defaultLogs() string {
	if d := os.Getenv("PROOFSTACK_AGENT_LOGS"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".claude/projects"
	}
	return filepath.Join(home, ".claude", "projects")
}

func gitOut(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// worktrees lists the folders of this repo's checkouts.
func worktrees() []string {
	var out []string
	for _, l := range strings.Split(gitOut(".", "worktree", "list", "--porcelain"), "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) usageCollect(args []string) error {
	fs := newFlags("usage collect")
	logs := fs.String("logs", "", "folder of agent session logs (default $PROOFSTACK_AGENT_LOGS, else ~/.claude/projects)")
	branch := fs.String("branch", "", "the PR's branch (default: the current git branch)")
	cwd := fs.String("cwd", "", "keep only log lines from these folders or below, comma separated (default: this repo's worktrees; any keeps every folder)")
	project := fs.String("project", "", "project name (default: the git repo's folder name)")
	pr := fs.Int("pr", 0, "the PR's number")
	ticket := fs.String("ticket", "", "the ticket (default: the first KEY-123 in the branch name)")
	ciFile := fs.String("ci", "", "the PR's CI minutes, from scripts/actions-cost --pr N --json")
	out := fs.String("o", "", "file to write (default usage/BRANCH.json; - writes nothing)")
	md := fs.String("markdown", "", "also write the PR description's Agent usage lines to this file")
	from := fs.String("from", "", "start from this usage file instead of reading logs, such as to add --ci in CI")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("pass the branch with --branch", "usage collect takes no arguments, got %d", len(pos))
	}
	if *logs == "" {
		*logs = defaultLogs()
	}
	var prior *usage.Record
	if *from != "" {
		if prior, err = readUsageFile(*from); err != nil {
			return err
		}
		if *branch == "" {
			*branch = prior.Branch
		}
	}
	if *branch == "" {
		*branch = gitOut(".", "rev-parse", "--abbrev-ref", "HEAD")
		if *branch == "" || *branch == "HEAD" {
			return badInput("pass --branch, or run it on the PR's branch", "no git branch to collect for")
		}
	}
	if *project == "" {
		if top := gitOut(".", "rev-parse", "--show-toplevel"); top != "" {
			*project = filepath.Base(top)
		}
	}
	var roots []string
	switch strings.TrimSpace(*cwd) {
	case "any":
	case "":
		// Another repo can use the same branch name, so by default keep only
		// this repo's folders: its main checkout and every worktree.
		roots = worktrees()
	default:
		for _, c := range strings.Split(*cwd, ",") {
			if c = strings.TrimSpace(c); c != "" {
				roots = append(roots, c)
			}
		}
	}
	var ci *usage.CI
	if *ciFile != "" {
		b, err := os.ReadFile(*ciFile)
		if err != nil {
			return badInput("give the JSON that scripts/actions-cost --pr N --json printed", "%v", err)
		}
		if ci, err = usage.ReadCI(b); err != nil {
			return badInput("give the JSON that scripts/actions-cost --pr N --json printed", "%s: %v", *ciFile, err)
		}
	}
	r := prior
	if r == nil {
		if r, err = usage.Collect(usage.Options{Logs: *logs, Branch: *branch, Cwd: roots, Project: *project, PR: *pr, Ticket: *ticket}); err != nil {
			return err
		}
	} else if *pr > 0 {
		r.PR = *pr
	}
	if ci != nil {
		r.SetCI(ci)
	}
	if *out == "" {
		*out = filepath.Join("usage", strings.NewReplacer("/", "-", "\\", "-").Replace(*branch)+".json")
	}
	if *out != "-" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if *md != "" {
		if err := os.WriteFile(*md, []byte(usage.Markdown(r)), 0o644); err != nil {
			return err
		}
	}
	doc := map[string]any{"usage": r}
	if *out != "-" {
		doc["file"] = *out
	}
	return a.result(doc, func(w io.Writer) {
		io.WriteString(w, usage.Markdown(r))
		if *out != "-" {
			fmt.Fprintf(w, "\nwrote %s\n", *out)
		}
	})
}

// readUsageFiles reads usage files, and every usage file in a folder.
func readUsageFiles(paths []string) ([]*usage.Record, error) {
	var files []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, badInput("give usage files or folders that exist", "%v", err)
		}
		if !info.IsDir() {
			files = append(files, p)
			continue
		}
		m, _ := filepath.Glob(filepath.Join(p, "*.json"))
		sort.Strings(m)
		files = append(files, m...)
	}
	var out []*usage.Record
	for _, f := range files {
		r, err := readUsageFile(f)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func readUsageFile(path string) (*usage.Record, error) {
	r := new(usage.Record)
	if err := readJSONFile(path, usage.Schema, r); err != nil {
		return nil, err
	}
	if errs := usage.Check(r); len(errs) > 0 {
		return nil, badInput(errs[0].Fix, "%s: %s: %s", path, errs[0].Path, errs[0].Message)
	}
	return r, nil
}

// readUsageFlag reads run's and evidence's --usage file, if any.
func readUsageFlag(path string) (*usage.Record, error) {
	if path == "" {
		return nil, nil
	}
	return readUsageFile(path)
}

func (a *app) usageReport(args []string) error {
	fs := newFlags("usage report")
	by := fs.String("by", usage.ByPR, "group by pr, ticket, day or project")
	tz := fs.String("tz", "UTC", "time zone that days start in, such as America/Chicago")
	md := fs.Bool("markdown", false, "print a Markdown table")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		pos = []string{"usage"}
	}
	loc, err := time.LoadLocation(*tz)
	if err != nil {
		return badInput("give a time zone name such as UTC or America/Chicago", "unknown time zone %q", *tz)
	}
	rs, err := readUsageFiles(pos)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return badInput("collect usage first with proofstack usage collect", "no usage files in %s", strings.Join(pos, ", "))
	}
	rep, err := usage.Totals(rs, *by, loc)
	if err != nil {
		return badInput("use --by pr, ticket, day or project", "%v", err)
	}
	return a.result(rep, func(w io.Writer) {
		if *md {
			io.WriteString(w, reportMarkdown(rep))
			return
		}
		printReport(w, rep)
	})
}

func tokensText(g usage.Group) string {
	if g.Tokens == nil {
		return "unknown"
	}
	if g.TokensPartial {
		return usage.Count(g.Tokens.Total()) + " (measured only)"
	}
	return usage.Count(g.Tokens.Total())
}

func ciText(g usage.Group) string {
	if g.CIMinutes == nil {
		return "unknown"
	}
	s := fmt.Sprintf("%d min, $%.2f", *g.CIMinutes, *g.CICost)
	if g.CIPartial {
		s += " (measured only)"
	}
	return s
}

func printReport(w io.Writer, rep *usage.Report) {
	rows := append(append([]usage.Group{}, rep.Groups...), rep.Total)
	for _, g := range rows {
		fmt.Fprintf(w, "%-24s %3d sessions  %8s  %5d calls  %14s tokens", g.Key, g.Sessions, usage.Duration(g.Seconds), g.Calls, tokensText(g))
		if rep.By != usage.ByDay {
			fmt.Fprintf(w, "  CI %s", ciText(g))
		}
		fmt.Fprintln(w)
	}
	for _, u := range rep.Total.Unknown {
		fmt.Fprintf(w, "not measured: %s\n", u)
	}
}

func reportMarkdown(rep *usage.Report) string {
	var b strings.Builder
	head := "| " + rep.By + " | sessions | session time | model calls | tokens |"
	sep := "|---|---:|---:|---:|---:|"
	if rep.By != usage.ByDay {
		head += " CI |"
		sep += "---:|"
	}
	b.WriteString(head + "\n" + sep + "\n")
	rows := append(append([]usage.Group{}, rep.Groups...), rep.Total)
	for i, g := range rows {
		key := g.Key
		if i == len(rows)-1 {
			key = "**total**"
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %d | %s |", key, g.Sessions, usage.Duration(g.Seconds), g.Calls, tokensText(g))
		if rep.By != usage.ByDay {
			fmt.Fprintf(&b, " %s |", ciText(g))
		}
		b.WriteString("\n")
	}
	if len(rep.Total.Unknown) > 0 {
		b.WriteString("\nNot measured:\n\n")
		for _, u := range rep.Total.Unknown {
			fmt.Fprintf(&b, "- %s\n", u)
		}
	}
	return b.String()
}

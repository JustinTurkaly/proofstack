package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/style"
	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/envstack/draft"
)

type initDoc struct {
	*draft.Result
	Dir     string   `json:"dir"`
	DryRun  bool     `json:"dry_run"`
	Written []string `json:"written"`
	// Lint is envstack lint on the written draft; dry runs skip it.
	Lint  *lintDoc `json:"lint,omitempty"`
	Stack string   `json:"stack_file"`
	// Draft is the stack file's text, so a dry run shows it.
	Draft string `json:"draft"`
	// Hook is the Claude Code session start hook init added (or found).
	Hook *hookInstallDoc `json:"hook,omitempty"`
	// EvidenceStyle is the look chosen for Proofstack's evidence pages,
	// kept in proofstack.config.json (HONEY-245); empty when none was chosen.
	EvidenceStyle string `json:"evidence_style,omitempty"`
}

// initCmd runs envstack init [--dir D] [--force] [--dry-run]: draft a stack
// file from the repo's compose file, cmd/ folders, config and .env files.
func (a *app) initCmd(args []string) error {
	flags := newFlags("init")
	dir := flags.String("dir", ".", "the repo to draft a stack file for")
	force := flags.Bool("force", false, "replace an existing envstack.yaml")
	dry := flags.Bool("dry-run", false, "show the draft, write nothing")
	hook := flags.Bool("hook", true, "add the Claude Code session start hook to .claude/settings.json (--hook=false skips it)")
	evStyle := flags.String("evidence-style", "", "the look of Proofstack's evidence pages: default, light, compact, or a .css file; saved in proofstack.config.json (asked at a terminal when not given)")
	pos, err := a.flags(flags, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("init takes flags only; run envstack init -h", "init doesn't take %q", pos[0])
	}
	stackPath := filepath.Join(*dir, "envstack.yaml")
	if _, err := os.Lstat(stackPath); !errors.Is(err, fs.ErrNotExist) && !*force && !*dry {
		return badInput("check it with envstack lint, or pass --force to draft a new one over it",
			"%s already exists", stackPath)
	}
	styleRoot := style.FindRoot(*dir)
	if *evStyle == "" && !a.json && !*dry && stdinIsTerminal() {
		*evStyle = askStyle(a.log, styleRoot)
	}
	if *evStyle != "" {
		// Check the style before writing anything, so a bad name changes nothing.
		if _, err := style.Load(styleRoot, *evStyle, "config"); err != nil {
			var se *style.Error
			if errors.As(err, &se) {
				return badInput(se.Fix, "%s", se.Msg)
			}
			return err
		}
	}
	res, err := draft.Draft(*dir)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return badInput("pass --dir with a repo folder", "%v", err)
		}
		return badInput("fix the file it names, then run envstack init again", "%v", err)
	}
	doc := &initDoc{Result: res, Dir: *dir, DryRun: *dry, Written: []string{}, Stack: stackPath, Draft: string(res.Stack)}
	if *hook {
		// Check the settings file first, so a bad one stops init before
		// it writes anything.
		if doc.Hook, err = installHook(*dir, true); err != nil {
			return err
		}
	}
	if !*dry {
		if err := os.WriteFile(stackPath, res.Stack, 0o644); err != nil {
			return err
		}
		doc.Written = append(doc.Written, stackPath)
		if doc.Lint, err = lintFile(stackPath); err != nil {
			return err
		}
		if *evStyle != "" {
			if _, err := style.Use(styleRoot, *evStyle); err != nil {
				return err
			}
			doc.Written = append(doc.Written, filepath.Join(styleRoot, style.ConfigFile))
		}
	}
	if *hook && !*dry {
		if doc.Hook, err = installHook(*dir, false); err != nil {
			return err
		}
		if doc.Hook.Added && !*dry {
			doc.Written = append(doc.Written, doc.Hook.Settings)
		}
	}
	doc.EvidenceStyle = *evStyle
	return a.result(doc, func(w io.Writer) { printInit(w, doc) })
}

func printInit(w io.Writer, doc *initDoc) {
	t := term.For(w)
	if doc.DryRun {
		fmt.Fprintf(w, "%s (dry run, nothing written)\n\n%s\n", doc.Stack, doc.Draft)
	}
	for _, p := range doc.Written {
		fmt.Fprintf(w, "%s wrote %s\n", t.Green("OK"), p)
	}
	if doc.Generated && strings.Contains(doc.Draft, "\ndependencies:") {
		fmt.Fprintf(w, "No compose file, so the stack file defines its dependencies; envstack up writes compose.envstack.yaml from it.\n")
	}
	if len(doc.Found) > 0 {
		fmt.Fprintf(w, "\nFound in the repo:\n")
		for _, f := range doc.Found {
			fmt.Fprintf(w, "  %s %s: %s (%s)\n", f.Kind, f.Name, f.Detail, where(f.File, f.Line))
		}
	}
	if len(doc.Guesses) > 0 {
		fmt.Fprintf(w, "\nGuessed, check these:\n")
		for _, g := range doc.Guesses {
			fmt.Fprintf(w, "  %s = %s: %s\n", g.Path, g.Value, g.Why)
		}
	}
	if len(doc.Couldnt) > 0 {
		fmt.Fprintf(w, "\nCouldn't settle:\n")
		for _, g := range doc.Couldnt {
			fmt.Fprintf(w, "  %s %s\n    fix: %s\n", t.Amber("WARN "), g.What, g.Fix)
		}
	}
	if doc.Lint != nil {
		fmt.Fprintf(w, "\nenvstack lint: %d error(s), %d warning(s)\n", doc.Lint.Errors, doc.Lint.Warnings)
		for _, p := range doc.Lint.Problems {
			fmt.Fprintf(w, "  %s %s: %s\n", p.Level, p.Path, p.Message)
		}
	}
	if doc.Hook != nil {
		fmt.Fprintln(w)
		printHookInstall(w, doc.Hook)
	}
	if doc.EvidenceStyle != "" {
		fmt.Fprintf(w, "\nEvidence pages use the %s style; change it any time with proofstack style use NAME.\n", doc.EvidenceStyle)
	}
	if !doc.DryRun {
		fmt.Fprintf(w, "\nNext: envstack up --dry-run, then envstack up.\n")
	}
}

// stdinIsTerminal reports whether init can ask a person a question.
func stdinIsTerminal() bool {
	f, ok := stdin.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// askStyle asks which look Proofstack's evidence pages should have. An
// empty answer keeps whatever applies already (the built-in default, or an
// org-wide $PROOFSTACK_STYLE) and writes nothing.
func askStyle(w io.Writer, root string) string {
	c, err := style.ReadConfig(root)
	if err != nil || c.EvidenceStyle != "" {
		return "" // already chosen; proofstack style use changes it
	}
	keep := style.Default
	if v := os.Getenv(style.EnvVar); v != "" {
		keep = v + " from $" + style.EnvVar
	}
	fmt.Fprintf(w, "Evidence page style? %s, or a .css file [%s]: ", strings.Join(style.Names(root), ", "), keep)
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	return strings.TrimSpace(line)
}

func where(file string, line int) string {
	switch {
	case file == "":
		return "drafted"
	case line > 0:
		return fmt.Sprintf("%s:%d", file, line)
	}
	return file
}

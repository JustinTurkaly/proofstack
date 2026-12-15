package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/JustinTurkaly/proofstack/core/style"
	"github.com/JustinTurkaly/proofstack/core/term"
)

// styleCmd runs proofstack style list|use|eject|add: the look of the plan,
// evidence and index pages (HONEY-245).
func (a *app) styleCmd(args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "list":
		return a.styleList(args)
	case "use":
		return a.styleUse(args)
	case "eject":
		return a.styleEject(args)
	case "add":
		return a.styleAdd(args)
	}
	return badInput("use proofstack style list, use, eject or add", "unknown style subcommand %q", sub)
}

func styleErr(err error) error {
	var se *style.Error
	if errors.As(err, &se) {
		return badInput(se.Fix, "%s", err.Error())
	}
	return err
}

type styleEntry struct {
	Name    string `json:"name"`
	From    string `json:"from"` // built-in, or the file in proofstack-styles
	Current bool   `json:"current"`
	Refused string `json:"refused,omitempty"` // why the file can't be used
}

func (a *app) styleList(args []string) error {
	fs := newFlags("style list")
	dir := fs.String("dir", ".", "a folder in the repo")
	if _, err := a.flags(fs, args); err != nil {
		return err
	}
	root := style.FindRoot(*dir)
	cur, err := style.Resolve(*dir, "")
	if err != nil {
		return styleErr(err)
	}
	var list []styleEntry
	for _, n := range style.Names(root) {
		s, err := style.Load(root, n, "")
		if err != nil {
			// One broken file shouldn't hide the rest: list it with why.
			list = append(list, styleEntry{Name: n, From: filepath.ToSlash(filepath.Join(style.Dir, n+".css")), Refused: err.Error()})
			continue
		}
		list = append(list, styleEntry{Name: n, From: builtinOr(s.From), Current: n == cur.Name})
	}
	doc := map[string]any{"root": root, "current": cur, "styles": list}
	return a.result(doc, func(w io.Writer) {
		st := term.For(w)
		for _, e := range list {
			mark := "  "
			if e.Current {
				mark = st.Green("* ")
			}
			if e.Refused != "" {
				fmt.Fprintf(w, "%s%-12s %s %s\n", mark, e.Name, st.Dim(e.From), st.Red("refused: "+e.Refused))
				continue
			}
			fmt.Fprintf(w, "%s%-12s %s\n", mark, e.Name, st.Dim(e.From))
		}
		fmt.Fprintf(w, "\n%s set by %s. Change it with proofstack style use NAME.\n", st.Bold(cur.Name), setBy(cur.Set))
	})
}

func builtinOr(from string) string {
	if from == "default" {
		return "built-in"
	}
	return from
}

func setBy(set string) string {
	switch set {
	case "config":
		return style.ConfigFile
	case "env":
		return "$" + style.EnvVar
	case "flag":
		return "--style"
	}
	return "nothing (the built-in default)"
}

func (a *app) styleUse(args []string) error {
	fs := newFlags("style use")
	dir := fs.String("dir", ".", "a folder in the repo")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("give one style: a built-in name, a name in proofstack-styles/, or a .css file; see proofstack style list", "give one style")
	}
	root := style.FindRoot(*dir)
	s, err := style.Use(root, pos[0])
	if err != nil {
		return styleErr(err)
	}
	cfg := filepath.Join(root, style.ConfigFile)
	return a.result(map[string]any{"style": s, "config": cfg}, func(w io.Writer) {
		fmt.Fprintf(w, "%s pages in this repo now use %s (%s). Commit %s so CI and teammates use it too.\n",
			term.For(w).Green("OK"), s.Name, s.From, cfg)
	})
}

func (a *app) styleEject(args []string) error {
	fs := newFlags("style eject")
	dir := fs.String("dir", ".", "a folder in the repo")
	force := fs.Bool("force", false, "replace the file if it is already there")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	root := style.FindRoot(*dir)
	name := ""
	if len(pos) == 1 {
		name = pos[0]
	} else if len(pos) > 1 {
		return badInput("give one built-in style to copy", "give one style")
	} else {
		cur, err := style.Resolve(*dir, "")
		if err != nil {
			return styleErr(err)
		}
		name = cur.Name
	}
	p, err := style.Eject(root, name, *force)
	if err != nil {
		return styleErr(err)
	}
	return a.result(map[string]any{"style": name, "file": p}, func(w io.Writer) {
		fmt.Fprintf(w, "%s wrote %s. Edit it: it replaces the built-in %s in this repo. Then proofstack style use %s if it isn't the repo's style yet.\n",
			term.For(w).Green("OK"), p, name, name)
	})
}

func (a *app) styleAdd(args []string) error {
	fs := newFlags("style add")
	dir := fs.String("dir", ".", "a folder in the repo")
	name := fs.String("name", "", "name to save it under in proofstack-styles/ (required)")
	sum := fs.String("sha256", "", "the preset's SHA-256, to pin it (required)")
	use := fs.Bool("use", false, "also make it the repo's style")
	force := fs.Bool("force", false, "replace a style already saved under that name")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || *name == "" {
		return badInput("proofstack style add --name NAME --sha256 HEX URL|FILE", "give a URL or file and --name")
	}
	root := style.FindRoot(*dir)
	p, err := style.Add(root, *name, pos[0], *sum, *force)
	if err != nil {
		return styleErr(err)
	}
	doc := map[string]any{"style": *name, "file": p, "source": pos[0], "sha256": *sum, "config": filepath.Join(root, style.ConfigFile)}
	if *use {
		if _, err := style.Use(root, *name); err != nil {
			return styleErr(err)
		}
		doc["used"] = true
	}
	return a.result(doc, func(w io.Writer) {
		fmt.Fprintf(w, "%s saved %s, pinned to its SHA-256. Commit it and %s so CI renders with it without downloading anything.\n",
			term.For(w).Green("OK"), p, style.ConfigFile)
	})
}

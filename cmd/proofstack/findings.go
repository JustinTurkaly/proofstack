package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/findings"
)

// findingsCmd reruns a proven-only review's findings (HONEY-226). It keeps
// the ones whose command still breaks the output the PR's intent requires,
// merges the ones that share a root cause, and drops remarks and findings
// that don't reproduce. It exits 1 while any finding is kept, which blocks
// the merge.
func (a *app) findingsCmd(args []string) error {
	fs := newFlags("findings")
	dir := fs.String("dir", ".", "folder to run each finding's command in")
	timeout := fs.Duration("timeout", 0, "longest a command may run (default 1m)")
	mdPath := fs.String("markdown", "", "also write the PR comment to this file")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("give one findings file: proofstack findings FINDINGS.json", "want one findings file, got %d", len(pos))
	}
	f := new(findings.File)
	if err := readJSONFile(pos[0], findings.Schema, f); err != nil {
		return err
	}
	if errs := findings.Check(f); len(errs) > 0 {
		doc := map[string]any{"file": pos[0], "problems": errs}
		if err := a.result(doc, func(w io.Writer) {
			fmt.Fprintf(w, "%s has %s:\n", pos[0], plural(len(errs), "problem"))
			for _, e := range errs {
				fmt.Fprintf(w, "  %s: %s\n    fix: %s\n", e.Path, e.Message, e.Fix)
			}
		}); err != nil {
			return err
		}
		return done(2)
	}
	if info, err := os.Stat(*dir); err != nil || !info.IsDir() {
		return badInput("give a folder that exists with --dir", "%s is not a folder", *dir)
	}
	r := findings.Run(f, findings.Options{Dir: *dir, Timeout: *timeout})
	if *mdPath != "" {
		if err := os.WriteFile(*mdPath, []byte(findings.Markdown(r)), 0o644); err != nil {
			return err
		}
	}
	if err := a.result(r, func(w io.Writer) { printFindings(w, r) }); err != nil {
		return err
	}
	if r.Blocking {
		return done(1)
	}
	return nil
}

func printFindings(w io.Writer, r *findings.Report) {
	fmt.Fprintf(w, "%s kept and %d left out, of %d\n", plural(r.Summary.Kept, "finding"), r.Summary.Dropped, r.Summary.Findings)
	for _, k := range r.Kept {
		fmt.Fprintf(w, "\nkept %s %s\n", strings.Join(k.IDs, ", "), k.Title)
		for _, rp := range k.Repros {
			fmt.Fprintf(w, "  $ %s\n    %s\n", rp.Command, strings.Join(rp.Broken, "; "))
		}
		if k.EARS != "" {
			fmt.Fprintf(w, "  proposed requirement: %s\n", k.EARS)
		}
	}
	for _, d := range r.Dropped {
		fmt.Fprintf(w, "\nleft out %s %s: %s\n", d.ID, d.Title, d.Reason)
	}
}

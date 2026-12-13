package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/coverage"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

// coverage lists every requirement with the scenarios that cover it and,
// given a run, how they did. It exits 1 when anything is left uncovered.
func (a *app) coverage(args []string) error {
	fs := newFlags("coverage")
	specPath := fs.String("spec", "", "requirements file (default: the spec named in DIR/proofstack.json, or DIR/spec.md)")
	planDir := fs.String("plan", "", "test folder (or give it as DIR)")
	runPath := fs.String("run", "", "a saved run, to add each requirement's result")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	dir := *planDir
	if dir == "" {
		if dir, err = oneDir(pos, false); err != nil {
			return err
		}
	} else if len(pos) > 0 {
		return badInput("give the test folder once, with --plan or as DIR", "too many arguments")
	}
	p, err := readTestPlan(dir, "")
	if err != nil {
		return err
	}
	if *specPath == "" {
		if *specPath, err = specPathFor(dir); err != nil {
			return err
		}
		if *specPath == "" {
			return badInput("give the requirements file with --spec FILE", "no spec found for %s", dir)
		}
	}
	s, err := readSpec(*specPath)
	if err != nil {
		return err
	}
	var r *run.Report
	if *runPath != "" {
		r = new(run.Report)
		if err := readJSONFile(*runPath, run.Schema, r); err != nil {
			return err
		}
	}
	c := coverage.Build(s, p, r)
	doc := map[string]any{"spec": *specPath, "plan": dir, "coverage": c}
	if *runPath != "" {
		doc["run"] = *runPath
	}
	if err := a.result(doc, func(w io.Writer) { printCoverage(w, c) }); err != nil {
		return err
	}
	if !c.Complete {
		return done(1)
	}
	return nil
}

func printCoverage(w io.Writer, c *coverage.Report) {
	sum := c.Summary
	fmt.Fprintf(w, "%d of %s covered", sum.Covered, plural(sum.Requirements, "requirement"))
	if c.HasRun {
		fmt.Fprintf(w, "; %d passed, %d failed, %d not run", sum.Passed, sum.Failed, sum.NotRun)
	}
	fmt.Fprintln(w)
	if len(c.Gaps) > 0 {
		fmt.Fprintln(w, "\nGaps:")
		for _, g := range c.Gaps {
			fmt.Fprintf(w, "  %s\n", g)
		}
	}
	fmt.Fprintln(w, "\nRequirements:")
	for _, q := range c.Requirements {
		by := "not covered"
		if q.Covered {
			var refs []string
			for _, b := range q.By {
				refs = append(refs, b.ID)
			}
			by = "covered by " + strings.Join(refs, ", ")
		}
		res := ""
		if q.Result != "" {
			res = "  " + strings.ReplaceAll(q.Result, "_", " ")
		}
		fmt.Fprintf(w, "  %-8s %s%s\n", q.ID, by, res)
	}
}

// specPathFor finds the spec for a test folder, or "" when it has none.
func specPathFor(dir string) (string, error) {
	meta, err := hurl.ReadMeta(dir)
	if err != nil {
		return "", err
	}
	return findSpec(dir, meta.Spec), nil
}

func readSpec(path string) (*spec.Doc, error) {
	return specFormatFor(path).Read([]string{path})
}

// readSpecOrIssue reads a spec like readSpec, but a file that can't be read
// at all comes back as a spec with that one issue, so status and the pages
// can still say what to do next.
func readSpecOrIssue(path string) (*spec.Doc, error) {
	d, err := readSpec(path)
	var se *spec.SyntaxError
	if !errors.As(err, &se) {
		return d, err
	}
	return &spec.Doc{
		Schema: spec.Schema,
		Source: spec.Source{Format: specFormatFor(path).Name(), Path: path},
		Issues: []spec.Issue{{Line: se.Line, Message: se.Message, Fix: fmt.Sprintf("fix line %d, column %d, then read it again", se.Line, se.Column)}},
	}, nil
}

// gapsFor returns the coverage gaps of a test folder's plan against its
// spec, for the top of the plan and evidence pages. A folder with no spec
// has none to show.
func gapsFor(dir string, p *plan.Plan) ([]string, error) {
	path, err := specPathFor(dir)
	if err != nil || path == "" {
		return nil, err
	}
	s, err := readSpecOrIssue(path)
	if err != nil {
		return nil, err
	}
	return coverage.Build(s, p, nil).Gaps, nil
}

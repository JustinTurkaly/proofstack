package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/coverage"
	"github.com/JustinTurkaly/proofstack/core/features"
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
	featuresDir := fs.String("features", "", "a features folder, to also report user-facing features with no requirement or plan")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	var fr *coverage.FeatureReport
	if *featuresDir != "" {
		if fr, err = featureCoverage(*featuresDir); err != nil {
			return err
		}
		if *planDir == "" && len(pos) == 0 {
			if *specPath != "" || *runPath != "" {
				return badInput("give the test folder too, with --plan or as DIR", "--spec and --run need a test folder")
			}
			doc := map[string]any{"features": fr}
			if err := a.result(doc, func(w io.Writer) { printFeatures(w, fr) }); err != nil {
				return err
			}
			if !fr.Complete {
				return done(1)
			}
			return nil
		}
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
	if fr != nil {
		doc["features"] = fr
	}
	print := func(w io.Writer) {
		printCoverage(w, c)
		if fr != nil {
			fmt.Fprintln(w)
			printFeatures(w, fr)
		}
	}
	if err := a.result(doc, print); err != nil {
		return err
	}
	if !c.Complete || (fr != nil && !fr.Complete) {
		return done(1)
	}
	return nil
}

// featureCoverage reads a features folder and every plan it names. Plan
// paths are relative to the folder that holds the features folder.
func featureCoverage(dir string) (*coverage.FeatureReport, error) {
	m, err := features.Read(dir)
	if err != nil {
		return nil, badInput("give the features folder, with a README.md and one file per feature", "can't read %s: %v", dir, err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(abs)
	plans := map[string]coverage.PlanSource{}
	for _, f := range m.Features {
		for _, path := range f.Plans {
			if _, ok := plans[path]; ok {
				continue
			}
			full := path
			if !filepath.IsAbs(full) {
				full = filepath.Join(root, path)
			}
			p, err := readFeaturePlan(full)
			plans[path] = coverage.PlanSource{Plan: p, Err: err}
		}
	}
	return coverage.BuildFeatures(m, plans), nil
}

// readFeaturePlan reads a test folder, or a Plan IR file.
func readFeaturePlan(path string) (*plan.Plan, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("there is no such file or folder")
	} else if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return readTestPlan(path, "")
	}
	p := new(plan.Plan)
	if err := readJSONFile(path, plan.Schema, p); err != nil {
		return nil, err
	}
	// A scenario's setup blocks are steps too, as they are once emitted.
	return plan.Expand(p)
}

func printFeatures(w io.Writer, fr *coverage.FeatureReport) {
	fmt.Fprintf(w, "%d of %s covered\n", fr.Summary.Covered, plural(fr.Summary.Features, "feature"))
	if len(fr.Gaps) > 0 {
		fmt.Fprintln(w, "\nFeature gaps:")
		for _, g := range fr.Gaps {
			fmt.Fprintf(w, "  %s\n", g)
		}
	}
	fmt.Fprintln(w, "\nFeatures:")
	for _, f := range fr.Features {
		state := "covered"
		if !f.Covered {
			state = "not covered"
		}
		var ids []string
		for _, q := range f.Requirements {
			ids = append(ids, q.ID)
		}
		reqs := strings.Join(ids, ", ")
		if reqs == "" {
			reqs = "none"
		}
		fmt.Fprintf(w, "  %-12s %s (%s)  requirements: %s\n", state, f.Title, f.File, reqs)
	}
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

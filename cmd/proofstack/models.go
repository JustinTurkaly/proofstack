package main

import (
	"fmt"
	"io"
	"os"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/formats/spec/ears"
	"github.com/JustinTurkaly/proofstack/formats/spec/gherkin"
	"github.com/JustinTurkaly/proofstack/schema"
)

func (a *app) validate(args []string) error {
	files, err := a.flags(newFlags("validate"), args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return badInput("give one or more .json files written by proofstack", "no files given")
	}
	type result struct {
		File   string         `json:"file"`
		Valid  bool           `json:"valid"`
		Errors []schema.Error `json:"errors"`
	}
	results := []result{}
	failed := false
	for _, f := range files {
		r := result{File: f, Errors: []schema.Error{}}
		b, err := os.ReadFile(f)
		if err == nil {
			var errs []schema.Error
			errs, err = core.Validate(b)
			r.Errors = append(r.Errors, errs...)
		}
		if err != nil {
			r.Errors = append(r.Errors, schema.Error{Path: "$", Message: err.Error(), Fix: "give a JSON file with a schema field"})
		}
		r.Valid = len(r.Errors) == 0
		failed = failed || !r.Valid
		results = append(results, r)
	}
	err = a.result(map[string]any{"valid": !failed, "files": results}, func(w io.Writer) {
		for _, r := range results {
			if r.Valid {
				fmt.Fprintf(w, "ok    %s\n", r.File)
				continue
			}
			fmt.Fprintf(w, "FAIL  %s (%s)\n", r.File, plural(len(r.Errors), "problem"))
			for _, e := range r.Errors {
				fmt.Fprintf(w, "      %s: %s\n        fix: %s\n", e.Path, e.Message, e.Fix)
			}
		}
	})
	if err == nil && failed {
		return done(2)
	}
	return err
}

func (a *app) schema(args []string) error {
	names, err := a.flags(newFlags("schema"), args)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return badInput("use proofstack schema spec, plan, run or replay", "give one schema name")
	}
	b, err := schema.Raw("proofstack." + names[0] + "/v1")
	if err != nil {
		return badInput("use spec, plan, run or replay", "unknown schema %q", names[0])
	}
	_, err = a.out.Write(b)
	return err
}

// specFormats are the spec readers and writers this build knows. The first
// is the default for files no format claims.
var specFormats = []spec.Format{ears.Format{}, gherkin.Format{}}

func specFormat(name string) (spec.Format, error) {
	for _, f := range specFormats {
		if f.Name() == name {
			return f, nil
		}
	}
	return nil, badInput("this build knows ears and gherkin", "unknown spec format %q", name)
}

// specFormatFor picks the format of a spec file by its name: .feature is
// Gherkin, anything else EARS.
func specFormatFor(path string) spec.Format {
	if (gherkin.Format{}).Detect(path) {
		return gherkin.Format{}
	}
	return ears.Format{}
}

func (a *app) spec(args []string) error {
	if len(args) == 0 {
		return badInput("use proofstack spec read or proofstack spec write", "give a spec subcommand")
	}
	switch args[0] {
	case "read":
		return a.specRead(args[1:])
	case "write":
		return a.specWrite(args[1:])
	}
	return badInput("use proofstack spec read or proofstack spec write", "unknown spec subcommand %q", args[0])
}

func (a *app) specRead(args []string) error {
	fs := newFlags("spec read")
	from := fs.String("from", "", "spec format of the files: ears or gherkin (default: by file name)")
	strict := fs.Bool("strict", false, "exit 2 if the files have any issues")
	files, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return badInput("give the file that holds the requirements, such as spec.md or spec.feature", "no spec files given")
	}
	f := specFormatFor(files[0])
	if *from != "" {
		if f, err = specFormat(*from); err != nil {
			return err
		}
	} else {
		for _, p := range files[1:] {
			if specFormatFor(p).Name() != f.Name() {
				return badInput("give files of one format, or name the format with --from", "%s and %s are in different spec formats", files[0], p)
			}
		}
	}
	d, err := f.Read(files)
	if err != nil {
		return err
	}
	err = a.result(d, func(w io.Writer) {
		st := term.For(w)
		fmt.Fprintf(w, "%s: %s, %s\n", st.Bold(d.Title), plural(len(d.Requirements), "requirement"), plural(len(d.Scenarios), "scenario"))
		for _, r := range d.Requirements {
			p := r.Pattern
			if p == "" && d.Source.Format == "ears" {
				p = "not EARS"
			}
			fmt.Fprintf(w, "  %s %s %s\n", st.Purple(fmt.Sprintf("%-8s", r.ID)), st.Dim(fmt.Sprintf("%-11s", p)), r.Text)
		}
		for _, is := range d.Issues {
			where := d.Source.Path
			if is.Line > 0 {
				where = fmt.Sprintf("%s:%d", where, is.Line)
			}
			fmt.Fprintf(w, "issue %s %s: %s\n      fix: %s\n", where, is.ID, is.Message, is.Fix)
		}
	})
	if err == nil && *strict && len(d.Issues) > 0 {
		return done(2)
	}
	return err
}

func (a *app) specWrite(args []string) error {
	fs := newFlags("spec write")
	to := fs.String("to", "ears", "spec format to write")
	out := fs.String("o", "", "file to write (default: stdout)")
	files, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(files) != 1 {
		return badInput("give one Spec IR file, such as the output of proofstack spec read --json", "give exactly one Spec IR file")
	}
	var d spec.Doc
	if err := readJSONFile(files[0], spec.Schema, &d); err != nil {
		return err
	}
	f, err := specFormat(*to)
	if err != nil {
		return err
	}
	md, err := f.Write(&d)
	if err != nil {
		return badInput("change the Spec IR so it fits the format, or write it in another format", "%v", err)
	}
	if *out == "" {
		if a.json {
			return a.writeJSON(map[string]string{"format": *to, "text": string(md)})
		}
		_, err = a.out.Write(md)
		return err
	}
	if err := os.WriteFile(*out, md, 0o644); err != nil {
		return err
	}
	return a.result(map[string]string{"format": *to, "file": *out}, func(w io.Writer) {
		fmt.Fprintf(w, "wrote %s\n", *out)
	})
}

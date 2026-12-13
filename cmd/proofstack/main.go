// Command proofstack turns specs into test plans, runs them and shows the evidence.
//
//	proofstack plan  [-o plan.html] DIR       write the plan as one self-contained HTML file
//	proofstack serve [-addr :8088] DIR        browse the plan and run single steps
//	proofstack json  DIR                      print the parsed plan as JSON
//	proofstack validate [--json] FILE...      check Spec, Plan or Run IR files against their schemas
//	proofstack schema NAME                    print a schema: spec, plan or run
//	proofstack emit [--to hurl] [-o DIR] PLAN.json      write Plan IR out as native test files
//	proofstack read [--from hurl] DIR                   read native test files back into Plan IR
//	proofstack run [-o run.json] [--vars FILE] DIR      run the tests and save Run IR
//	proofstack spec read [--json] [--strict] FILE...   read EARS Markdown into Spec IR
//	proofstack spec write [-o FILE] SPEC.json          write Spec IR back out as EARS Markdown
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/render"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/formats/spec/ears"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
	"github.com/JustinTurkaly/proofstack/schema"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "plan":
		err = planCmd(args)
	case "serve":
		err = serveCmd(args)
	case "json":
		err = jsonCmd(args)
	case "validate":
		err = validateCmd(args)
	case "schema":
		err = schemaCmd(args)
	case "spec":
		err = specCmd(args)
	case "emit":
		err = emitCmd(args)
	case "read":
		err = readCmd(args)
	case "run":
		err = runCmd(args)
	default:
		usage()
	}
	var bad badInput
	if errors.As(err, &bad) {
		os.Exit(2)
	}
	var ex exitCode
	if errors.As(err, &ex) {
		os.Exit(int(ex))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "proofstack:", err)
		os.Exit(1)
	}
}

// badInput means the input files have problems, already reported. It exits 2.
type badInput struct{}

func (badInput) Error() string { return "bad input" }

// exitCode ends the command with that code, after its output is written.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit %d", int(e)) }

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  proofstack plan  [-o plan.html] DIR   write the plan as one self-contained HTML file
  proofstack serve [-addr :8088] DIR    browse the plan and run single steps
  proofstack json  DIR                  print the parsed plan as JSON
  proofstack validate [--json] FILE...  check Spec, Plan or Run IR files against their schemas
  proofstack schema NAME                print a schema: spec, plan or run
  proofstack emit [--to hurl] [-o DIR] PLAN.json   write Plan IR out as native test files
  proofstack read [--from hurl] DIR                read native test files back into Plan IR
  proofstack run [-o run.json] [--vars FILE] DIR   run the tests and save Run IR
  proofstack spec read [--json] [--strict] FILE...  read EARS Markdown into Spec IR
  proofstack spec write [-o FILE] SPEC.json         write Spec IR back out as EARS Markdown`)
	os.Exit(2)
}

func page(p *hurl.Plan, live bool) ([]byte, error) {
	return render.PlanPage(p.Title, p, live)
}

func oneDir(fs *flag.FlagSet) (string, error) {
	if fs.NArg() != 1 {
		return "", errors.New("give exactly one folder of .hurl files")
	}
	return filepath.Clean(fs.Arg(0)), nil
}

func jsonCmd(args []string) error {
	fs := flag.NewFlagSet("json", flag.ExitOnError)
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	p, err := hurl.LoadPlan(dir)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

func planCmd(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	out := fs.String("o", "plan.html", "file to write")
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	p, err := hurl.LoadPlan(dir)
	if err != nil {
		return err
	}
	html, err := page(p, false)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, html, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d scenarios, %d steps)\n", *out, len(p.Scenarios), p.Steps)
	return nil
}

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8088", "address to listen on")
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	if _, err := hurl.LoadPlan(dir); err != nil {
		return err
	}
	if _, err := exec.LookPath("hurl"); err != nil {
		log.Printf("warning: hurl is not on PATH, so Run will not work until it is installed")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := hurl.LoadPlan(dir) // re-read so edits show on reload
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		html, err := page(p, true)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(html)
	})
	mux.HandleFunc("GET /api/plan", func(w http.ResponseWriter, r *http.Request) {
		p, err := hurl.LoadPlan(dir)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, p)
	})
	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			File  string `json:"file"`
			Entry int    `json:"entry"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request"})
			return
		}
		res, err := hurl.RunStep(r.Context(), dir, in.File, in.Entry)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})
	log.Printf("proofstack: %s on http://%s", dir, *addr)
	return http.ListenAndServe(*addr, mux)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func validateCmd(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print results as JSON")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("give one or more Spec, Plan or Run IR files")
	}
	type result struct {
		File   string         `json:"file"`
		Valid  bool           `json:"valid"`
		Errors []schema.Error `json:"errors"`
	}
	var results []result
	failed := false
	for _, f := range fs.Args() {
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
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(map[string]any{"valid": !failed, "files": results}); err != nil {
			return err
		}
	} else {
		for _, r := range results {
			if r.Valid {
				fmt.Printf("ok    %s\n", r.File)
				continue
			}
			fmt.Printf("FAIL  %s (%d problems)\n", r.File, len(r.Errors))
			for _, e := range r.Errors {
				fmt.Printf("      %s: %s\n        fix: %s\n", e.Path, e.Message, e.Fix)
			}
		}
	}
	if failed {
		return badInput{}
	}
	return nil
}

func schemaCmd(args []string) error {
	if len(args) != 1 {
		return errors.New("give a schema name: spec, plan or run")
	}
	b, err := schema.Raw("proofstack." + args[0] + "/v1")
	if err != nil {
		return fmt.Errorf("unknown schema %q: use spec, plan or run", args[0])
	}
	_, err = os.Stdout.Write(b)
	return err
}

// specFormats are the spec readers and writers this build knows. v0.1 has EARS only.
var specFormats = []spec.Format{ears.Format{}}

func specFormat(name string) (spec.Format, error) {
	for _, f := range specFormats {
		if f.Name() == name {
			return f, nil
		}
	}
	return nil, fmt.Errorf("unknown spec format %q: this build knows ears", name)
}

func specCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("give a spec subcommand: read or write")
	}
	switch args[0] {
	case "read":
		return specReadCmd(args[1:])
	case "write":
		return specWriteCmd(args[1:])
	}
	return fmt.Errorf("unknown spec subcommand %q: use read or write", args[0])
}

func specReadCmd(args []string) error {
	fs := flag.NewFlagSet("spec read", flag.ExitOnError)
	from := fs.String("from", "ears", "spec format of the files")
	asJSON := fs.Bool("json", false, "print the Spec IR as JSON")
	strict := fs.Bool("strict", false, "exit 2 if any line is not clean EARS")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("give one or more spec files")
	}
	f, err := specFormat(*from)
	if err != nil {
		return err
	}
	d, err := f.Read(fs.Args())
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(d); err != nil {
			return err
		}
	} else {
		fmt.Printf("%s: %d requirements, %d scenarios\n", d.Title, len(d.Requirements), len(d.Scenarios))
		for _, r := range d.Requirements {
			p := r.Pattern
			if p == "" {
				p = "not EARS"
			}
			fmt.Printf("  %-8s %-11s %s\n", r.ID, p, r.Text)
		}
		for _, is := range d.Issues {
			where := d.Source.Path
			if is.Line > 0 {
				where = fmt.Sprintf("%s:%d", where, is.Line)
			}
			fmt.Printf("issue %s %s: %s\n      fix: %s\n", where, is.ID, is.Message, is.Fix)
		}
	}
	if *strict && len(d.Issues) > 0 {
		return badInput{}
	}
	return nil
}

func specWriteCmd(args []string) error {
	fs := flag.NewFlagSet("spec write", flag.ExitOnError)
	to := fs.String("to", "ears", "spec format to write")
	out := fs.String("o", "", "file to write (default: stdout)")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("give exactly one Spec IR file")
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	var d spec.Doc
	if err := json.Unmarshal(b, &d); err != nil {
		return err
	}
	if d.Schema != spec.Schema {
		return fmt.Errorf("%s is not Spec IR (schema %q)", fs.Arg(0), d.Schema)
	}
	f, err := specFormat(*to)
	if err != nil {
		return err
	}
	md, err := f.Write(&d)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(md)
		return err
	}
	return os.WriteFile(*out, md, 0o644)
}

func emitCmd(args []string) error {
	fs := flag.NewFlagSet("emit", flag.ExitOnError)
	to := fs.String("to", "hurl", "test format to write")
	out := fs.String("o", ".", "folder to write the files to")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("give exactly one Plan IR file")
	}
	if *to != "hurl" {
		return fmt.Errorf("unknown test format %q: this build knows hurl", *to)
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if errs, err := core.Validate(b); err != nil || len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "%s: %s: %s\n  fix: %s\n", fs.Arg(0), e.Path, e.Message, e.Fix)
		}
		if err != nil {
			return err
		}
		return badInput{}
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if p.Schema != plan.Schema {
		fmt.Fprintf(os.Stderr, "%s is not Plan IR (schema %q)\n  fix: give a file with schema %q, such as the output of proofstack read\n", fs.Arg(0), p.Schema, plan.Schema)
		return badInput{}
	}
	files, gaps := hurl.Emit(&p)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(*out, f.Name), f.Data, 0o644); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", filepath.Join(*out, f.Name))
	}
	for _, g := range gaps {
		fmt.Fprintf(os.Stderr, "skipped %s\n", g)
	}
	if len(gaps) > 0 {
		return badInput{}
	}
	return nil
}

func readCmd(args []string) error {
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	from := fs.String("from", "hurl", "test format of the files")
	fs.Parse(args)
	if *from != "hurl" {
		return fmt.Errorf("unknown test format %q: this build knows hurl", *from)
	}
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	p, err := hurl.ReadPlan(dir)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	out := fs.String("o", "run.json", "file to save the Run IR to")
	vars := fs.String("vars", "", "variables file (default: vars.env in the folder)")
	commit := fs.String("commit", "", "commit under test, saved with the run")
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	res, err := hurl.Run(context.Background(), dir, hurl.RunOptions{VarsFile: *vars, Commit: *commit})
	if errors.Is(err, hurl.ErrNoHurl) {
		fmt.Fprintln(os.Stderr, "proofstack:", err)
		return exitCode(3)
	}
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(res.Report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	r := res.Report
	fmt.Printf("%s: %d passed, %d failed, %d skipped, %d errored. Saved %s\n",
		r.Status, r.Summary.Passed, r.Summary.Failed, r.Summary.Skipped, r.Summary.Errored, *out)
	for _, sc := range r.Scenarios {
		for _, st := range sc.Steps {
			if st.Status == "failed" || st.Status == "errored" {
				fmt.Printf("  %s %s %s\n", st.Status, st.ID, st.Name)
				for _, e := range st.Expects {
					if e.Status == "failed" {
						fmt.Printf("    expected %s %s %s, got %s\n", subjectOf(e.Subject, e.Name, e.Path), e.Op, string(e.Expected), string(e.Actual))
					}
				}
				if st.Error != "" {
					fmt.Printf("    %s\n", strings.ReplaceAll(st.Error, "\n", "\n    "))
				}
			}
		}
	}
	// Hurl exits 0 when every check passed, 3 on a runtime error and 4 when
	// a check failed. Proofstack's own codes: 0 passed, 1 tests failed or errored.
	if res.HurlExit != 0 {
		if res.HurlExit == 3 || res.HurlExit == 4 {
			return exitCode(1)
		}
		return exitCode(2)
	}
	return nil
}

func subjectOf(subject, name, path string) string {
	switch {
	case name != "":
		return subject + " " + name
	case path != "":
		return path
	}
	return subject
}

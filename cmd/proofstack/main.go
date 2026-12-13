// Command proofstack turns specs into test plans, runs them and shows the evidence.
//
//	proofstack plan  [-o plan.html] DIR       write the plan as one self-contained HTML file
//	proofstack serve [-addr :8088] DIR        browse the plan and run single steps
//	proofstack json  DIR                      print the parsed plan as JSON
//	proofstack validate [--json] FILE...      check Spec, Plan or Run IR files against their schemas
//	proofstack schema NAME                    print a schema: spec, plan or run
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/render"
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
	default:
		usage()
	}
	var bad badInput
	if errors.As(err, &bad) {
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "proofstack:", err)
		os.Exit(1)
	}
}

// badInput means the input files have problems, already reported. It exits 2.
type badInput struct{}

func (badInput) Error() string { return "bad input" }

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  proofstack plan  [-o plan.html] DIR   write the plan as one self-contained HTML file
  proofstack serve [-addr :8088] DIR    browse the plan and run single steps
  proofstack json  DIR                  print the parsed plan as JSON
  proofstack validate [--json] FILE...  check Spec, Plan or Run IR files against their schemas
  proofstack schema NAME                print a schema: spec, plan or run`)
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

// Command proofstack turns specs into test plans, runs them and shows the evidence.
//
//	proofstack plan  [-o plan.html] DIR       write the plan as one self-contained HTML file
//	proofstack serve [-addr :8088] DIR        browse the plan and run single steps
//	proofstack json  DIR                      print the parsed plan as JSON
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

	"github.com/JustinTurkaly/proofstack/core/render"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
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
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "proofstack:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  proofstack plan  [-o plan.html] DIR   write the plan as one self-contained HTML file
  proofstack serve [-addr :8088] DIR    browse the plan and run single steps
  proofstack json  DIR                  print the parsed plan as JSON`)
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

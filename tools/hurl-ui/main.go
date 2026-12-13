// Command hurl-ui shows a folder of .hurl files as a readable test plan.
//
//	hurl-ui serve  [-addr :8088] DIR          # browse the plan and run single steps
//	hurl-ui render [-o plan.html] DIR         # write the plan as one self-contained HTML file
//	hurl-ui json   DIR                        # print the parsed plan as JSON
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed web/plan.html
var planPage string

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = serveCmd(args)
	case "render":
		err = renderCmd(args)
	case "json":
		err = jsonCmd(args)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hurl-ui:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  hurl-ui serve  [-addr :8088] DIR    browse the plan and run single steps
  hurl-ui render [-o plan.html] DIR   write the plan as one self-contained HTML file
  hurl-ui json   DIR                  print the parsed plan as JSON`)
	os.Exit(2)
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
	p, err := LoadPlan(dir)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

func renderCmd(args []string) error {
	fs := flag.NewFlagSet("render", flag.ExitOnError)
	out := fs.String("o", "plan.html", "file to write")
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	p, err := LoadPlan(dir)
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

// page fills the HTML template with the plan. live turns on the Run buttons.
func page(p *Plan, live bool) ([]byte, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	t, err := template.New("plan").Delims("[[", "]]").Parse(planPage)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, map[string]any{
		"Title": p.Title,
		// html/template escapes this safely for a <script> context.
		"Data": template.JS(escapeScript(data)),
		"Live": live,
	})
	return buf.Bytes(), err
}

// escapeScript keeps the JSON from closing the <script> tag it sits in.
func escapeScript(b []byte) string {
	s := string(b)
	s = strings.ReplaceAll(s, "<", `<`)
	s = strings.ReplaceAll(s, ">", `>`)
	s = strings.ReplaceAll(s, "&", `&`)
	s = strings.ReplaceAll(s, " ", ` `)
	s = strings.ReplaceAll(s, " ", ` `)
	return s
}

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8088", "address to listen on")
	fs.Parse(args)
	dir, err := oneDir(fs)
	if err != nil {
		return err
	}
	if _, err := LoadPlan(dir); err != nil {
		return err
	}
	if _, err := exec.LookPath("hurl"); err != nil {
		log.Printf("warning: hurl is not on PATH, so Run will not work until it is installed")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := LoadPlan(dir) // re-read so edits show on reload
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
		p, err := LoadPlan(dir)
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
		res, err := runStep(r.Context(), dir, in.File, in.Entry)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})
	log.Printf("hurl-ui: %s on http://%s", dir, *addr)
	return http.ListenAndServe(*addr, mux)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// RunResult is what the page shows after Run.
type RunResult struct {
	OK       bool          `json:"ok"`
	Status   int           `json:"status"`
	Time     string        `json:"time"`
	Tries    int           `json:"tries"`
	Body     string        `json:"body"`
	Asserts  []AssertState `json:"asserts"`
	Captures []CaptureVal  `json:"captures,omitempty"`
	Error    string        `json:"error,omitempty"`
}

// CaptureVal is a value a step saved for later steps.
type CaptureVal struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// AssertState is the outcome of every assert on one line of the file.
type AssertState struct {
	Line    int    `json:"line"`
	OK      bool   `json:"ok"`
	Actual  string `json:"actual,omitempty"`
	Message string `json:"message,omitempty"`
}

// runStep runs entries 1..entry of one file, so captures from earlier
// steps are set, and reports on the last one.
func runStep(ctx context.Context, dir, file string, entry int) (*RunResult, error) {
	// Only plain names of .hurl files that are in the folder.
	if file != filepath.Base(file) || !strings.HasSuffix(file, ".hurl") {
		return nil, errors.New("unknown file")
	}
	path := filepath.Join(dir, file)
	if _, err := os.Stat(path); err != nil {
		return nil, errors.New("unknown file")
	}
	if entry < 1 {
		return nil, errors.New("bad step number")
	}
	hurl, err := exec.LookPath("hurl")
	if err != nil {
		return nil, errors.New("hurl is not installed or not on PATH")
	}
	tmp, err := os.MkdirTemp("", "hurl-ui-run-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	args := []string{"--to-entry", strconv.Itoa(entry), "--json", "--report-json", tmp}
	if vf := VarsFile(dir); vf != "" {
		args = append(args, "--variables-file", vf)
	}
	args = append(args, path)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, hurl, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = new(bytes.Buffer)
	runErr := cmd.Run()

	report, err := os.ReadFile(filepath.Join(tmp, "report.json"))
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		return nil, fmt.Errorf("hurl did not run: %s", msg)
	}
	var files []struct {
		Entries []struct {
			Index    int          `json:"index"`
			Time     int          `json:"time"`
			Captures []CaptureVal `json:"captures"`
			Asserts  []struct {
				Line    int    `json:"line"`
				Success bool   `json:"success"`
				Message string `json:"message"`
			} `json:"asserts"`
			Calls []struct {
				Timings struct {
					Begin time.Time `json:"begin_call"`
					End   time.Time `json:"end_call"`
				} `json:"timings"`
				Response struct {
					Status int    `json:"status"`
					Body   string `json:"body"`
				} `json:"response"`
			} `json:"calls"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(report, &files); err != nil || len(files) == 0 {
		return nil, errors.New("could not read hurl's report")
	}
	entries := files[0].Entries
	res := &RunResult{OK: runErr == nil}
	var first, end time.Time
	last := -1
	for i, e := range entries {
		if e.Index != entry {
			continue
		}
		res.Tries++
		last = i
		for _, c := range e.Calls {
			if first.IsZero() {
				first = c.Timings.Begin
			}
			end = c.Timings.End
		}
	}
	if last < 0 {
		if n := len(entries); n > 0 {
			res.Error = fmt.Sprintf("step %d did not run because step %d failed", entry, entries[n-1].Index)
		} else {
			res.Error = "nothing ran"
		}
		res.OK = false
		return res, nil
	}
	e := entries[last]
	res.Time = fmtDur(end.Sub(first))
	res.Captures = e.Captures
	if n := len(e.Calls); n > 0 {
		c := e.Calls[n-1].Response
		res.Status = c.Status
		if c.Body != "" {
			if b, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(c.Body))); err == nil {
				res.Body = string(b)
			}
		}
	}
	byLine := map[int]*AssertState{}
	var order []int
	for _, a := range e.Asserts {
		st, ok := byLine[a.Line]
		if !ok {
			st = &AssertState{Line: a.Line, OK: true}
			byLine[a.Line] = st
			order = append(order, a.Line)
		}
		if !a.Success {
			st.OK = false
			if st.Message == "" {
				st.Message = a.Message
				st.Actual = actualFrom(a.Message)
			}
		}
	}
	for _, l := range order {
		res.Asserts = append(res.Asserts, *byLine[l])
	}
	res.OK = res.OK || allOK(res.Asserts)
	return res, nil
}

func allOK(a []AssertState) bool {
	for _, s := range a {
		if !s.OK {
			return false
		}
	}
	return len(a) > 0
}

var reActual = regexp.MustCompile(`actual(?: value is|:)\s*(?:(\w+)\s+)?<(.*)>`)

// actualFrom pulls the actual value out of a hurl error message.
func actualFrom(msg string) string {
	if m := reActual.FindStringSubmatch(msg); m != nil {
		if m[1] == "string" {
			return strconv.Quote(m[2])
		}
		return m[2]
	}
	if strings.Contains(msg, "does not exist") || strings.Contains(msg, "none") {
		return "nothing"
	}
	return ""
}

func fmtDur(d time.Duration) string {
	switch {
	case d < 0:
		return ""
	case d < time.Millisecond:
		return "<1 ms"
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

package hurl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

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

// RunStep runs entries 1..entry of one file, so captures from earlier
// steps are set, and reports on the last one.
func RunStep(ctx context.Context, dir, file string, entry int) (*RunResult, error) {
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
	tmp, err := os.MkdirTemp("", "proofstack-run-")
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

// reActualCount is how Hurl reports a failed isEmpty: the size it found.
var reActualCount = regexp.MustCompile(`actual:\s*count equals to (\d+)`)

// actualFrom pulls the actual value out of a hurl error message.
func actualFrom(msg string) string {
	if m := reActual.FindStringSubmatch(msg); m != nil {
		if m[1] == "string" {
			return strconv.Quote(m[2])
		}
		return m[2]
	}
	if m := reActualCount.FindStringSubmatch(msg); m != nil {
		return m[1]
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

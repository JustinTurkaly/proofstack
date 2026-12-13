// Package junit reads a JUnit XML report into Run IR, so a suite that runs
// in its own tool (pytest, Jest, Go, Maven) still gets an evidence page.
// It only reads: there is no plan to write and nothing to run.
package junit

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

type suites struct {
	XMLName xml.Name
	Name    string  `xml:"name,attr"`
	Suites  []suite `xml:"testsuite"`
}

type suite struct {
	Name      string  `xml:"name,attr"`
	Time      string  `xml:"time,attr"`
	Timestamp string  `xml:"timestamp,attr"`
	Cases     []tcase `xml:"testcase"`
	Suites    []suite `xml:"testsuite"` // some tools nest suites
}

type tcase struct {
	Name      string   `xml:"name,attr"`
	Classname string   `xml:"classname,attr"`
	Time      string   `xml:"time,attr"`
	Failure   *problem `xml:"failure"`
	Error     *problem `xml:"error"`
	Skipped   *problem `xml:"skipped"`
}

type problem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

// ErrNotJUnit means the file has no <testsuites> or <testsuite> root.
var ErrNotJUnit = errors.New("not a JUnit XML report: the root must be <testsuites> or <testsuite>")

// ReadFile reads a JUnit XML file. Each test suite becomes a scenario and
// each test case a step, with its status and time; a failure's message
// becomes the step's error.
func ReadFile(path, commit string) (*run.Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r, err := Read(f, commit)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Plan.Title == "" {
		r.Plan.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return r, nil
}

// Read reads a JUnit XML report from r.
func Read(in io.Reader, commit string) (*run.Report, error) {
	b, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	var root suites
	if err := xml.Unmarshal(b, &root); err != nil {
		return nil, err
	}
	var all []suite
	switch root.XMLName.Local {
	case "testsuites":
		all = root.Suites
	case "testsuite":
		var one suite
		if err := xml.Unmarshal(b, &one); err != nil {
			return nil, err
		}
		all = []suite{one}
	default:
		return nil, ErrNotJUnit
	}
	r := &run.Report{Schema: run.Schema, Format: "junit", Commit: commit, Plan: run.PlanRef{Title: root.Name}}
	var walk func(s suite)
	walk = func(s suite) {
		if len(s.Cases) > 0 {
			r.Scenarios = append(r.Scenarios, scenario(s, len(r.Scenarios)+1))
			if r.StartedAt.IsZero() {
				r.StartedAt = parseTime(s.Timestamp)
			}
		}
		for _, c := range s.Suites {
			walk(c)
		}
	}
	for _, s := range all {
		walk(s)
	}
	for _, sc := range r.Scenarios {
		r.DurationMs += sc.DurationMs
	}
	r.Status, r.Summary = run.RollUp(r.Scenarios)
	return r, nil
}

func scenario(s suite, n int) run.Scenario {
	sc := run.Scenario{ID: fmt.Sprintf("S%d", n), Title: s.Name, Steps: []run.Step{}}
	if sc.Title == "" {
		sc.Title = fmt.Sprintf("Suite %d", n)
	}
	var sum int64
	for i, c := range s.Cases {
		st := run.Step{ID: fmt.Sprintf("%s.%d", sc.ID, i+1), Name: c.Name, Status: run.Passed, DurationMs: ms(c.Time)}
		if c.Classname != "" && !strings.Contains(s.Name, c.Classname) {
			st.Name = c.Classname + ": " + c.Name
		}
		switch {
		case c.Error != nil:
			st.Status, st.Error = run.Errored, c.Error.text()
		case c.Failure != nil:
			st.Status, st.Error = run.Failed, c.Failure.text()
		case c.Skipped != nil:
			st.Status, st.Error = run.Skipped, strings.TrimSpace(c.Skipped.Message)
		}
		sum += st.DurationMs
		sc.Steps = append(sc.Steps, st)
	}
	sc.DurationMs = ms(s.Time)
	if sc.DurationMs == 0 {
		sc.DurationMs = sum
	}
	sc.Status = run.ScenarioStatus(sc.Steps)
	return sc
}

// text is the problem's message, then its body when the body says more.
func (p *problem) text() string {
	msg, body := strings.TrimSpace(p.Message), strings.TrimSpace(p.Text)
	switch {
	case msg == "":
		msg = body
	case body != "" && !strings.Contains(msg, body):
		msg += "\n" + body
	}
	if msg == "" {
		msg = strings.TrimSpace(p.Type)
	}
	return msg
}

// ms turns JUnit's seconds ("1.25", "1,250.5") into milliseconds.
func ms(s string) int64 {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int64(math.Round(f * 1000))
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

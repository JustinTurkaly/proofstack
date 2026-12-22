package xcuitest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// node is one entry of `xcresulttool get test-results tests`.
type node struct {
	ID       string  `json:"nodeIdentifier"`
	Type     string  `json:"nodeType"`
	Name     string  `json:"name"`
	Result   string  `json:"result"`
	Seconds  float64 `json:"durationInSeconds"`
	Duration string  `json:"duration"` // such as 1m 4s, where the seconds aren't given
	Children []node  `json:"children"`
}

// exported is one test's entry in the manifest.json that `xcresulttool
// export attachments` writes.
type exported struct {
	Test  string `json:"testIdentifier"`
	Files []file `json:"attachments"`
}

type file struct {
	Name       string `json:"exportedFileName"`
	Suggested  string `json:"suggestedHumanReadableName"` // the attachment's name, with more after it
	Failure    bool   `json:"isAssociatedWithFailure"`
	Repetition int    `json:"repetitionNumber"`
	Device     string `json:"deviceId"`
	Config     string `json:"configurationName"`
	Bytes      int64  `json:"-"`
}

// record is one thing ProofstackSteps.swift kept.
type record struct {
	Proofstack string          `json:"proofstack"`
	N          int             `json:"n"`
	Type       string          `json:"type"` // start, saw, picture, skip or end
	Step       string          `json:"step"`
	Name       string          `json:"name"`
	Check      string          `json:"check"`
	Value      json.RawMessage `json:"value"`
	Picture    string          `json:"picture"`
	Failures   int             `json:"failures"` // at a start, the test's so far; at an end, the step's
	Error      string          `json:"error"`
	AtMs       int64           `json:"at_ms"`
}

const (
	recordName    = "proofstack-record"
	recordVersion = "app-step/v1"
	maxRecord     = 1 << 20
)

// test is one test's result: its last try, when it was tried again.
type test struct {
	Result   string
	Ms       int64
	Failures []string // each as Xcode words it, after the file and line
	Tries    int
	Records  []record
	Files    []file
}

type results struct {
	Commit string
	Dirty  bool             // files were changed since the commit
	Tests  map[string]*test // by Class/method
}

func readResults(dir string) (*results, error) {
	var tree struct {
		Nodes []node `json:"testNodes"`
	}
	if err := readJSON(filepath.Join(dir, "tests.json"), &tree); err != nil {
		return nil, err
	}
	res := &results{Tests: map[string]*test{}}
	for _, n := range tree.Nodes {
		res.collect(n)
	}
	var from struct {
		Commit string `json:"commit"`
		Dirty  bool   `json:"dirty"`
	}
	if err := readJSON(filepath.Join(dir, "export.json"), &from); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	res.Commit, res.Dirty = from.Commit, from.Dirty
	var manifest []exported
	if err := readJSON(filepath.Join(dir, "attachments", "manifest.json"), &manifest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range manifest {
		t := res.Tests[testID(e.Test)]
		if t == nil {
			continue
		}
		// Two devices' records would mix, and one could hide the other.
		for _, f := range e.Files {
			if f.Device != e.Files[0].Device || f.Config != e.Files[0].Config {
				return nil, fmt.Errorf("%s ran on more than one device or configuration; test one destination and one configuration, and save each one's results on their own", testID(e.Test))
			}
		}
		last := 0
		for _, f := range e.Files {
			last = max(last, f.Repetition)
		}
		if t.Tries > 1 && last == 0 {
			return nil, fmt.Errorf("%s was tried %d times, and the saved files don't say which try they are from; run it without retries", testID(e.Test), t.Tries)
		}
		t.Tries = max(t.Tries, last)
		for _, f := range e.Files {
			// A last try that kept nothing is not the try before it.
			if t.Tries > 1 && f.Repetition != t.Tries || f.Name != filepath.Base(f.Name) || !filepath.IsLocal(f.Name) {
				continue
			}
			if !strings.HasPrefix(f.Suggested, recordName) {
				if fi, err := os.Stat(filepath.Join(dir, "attachments", f.Name)); err == nil {
					f.Bytes = fi.Size()
					t.Files = append(t.Files, f)
				}
				continue
			}
			r, err := readRecord(filepath.Join(dir, "attachments", f.Name))
			if err != nil {
				return nil, err
			}
			t.Records = append(t.Records, r)
		}
		slices.SortStableFunc(t.Records, func(a, b record) int { return a.N - b.N })
	}
	return res, nil
}

// testID is how a plan names a test: SendTests/testSend for Xcode's
// SendTests/testSend().
func testID(id string) string { return strings.TrimSuffix(id, "()") }

func (r *results) collect(n node) {
	if n.Type != "Test Case" {
		for _, c := range n.Children {
			r.collect(c)
		}
		return
	}
	t := &test{Result: n.Result, Ms: int64(n.Seconds * 1000), Tries: 1}
	if t.Ms == 0 {
		if d, err := time.ParseDuration(strings.ReplaceAll(n.Duration, " ", "")); err == nil {
			t.Ms = d.Milliseconds()
		}
	}
	r.Tests[testID(n.ID)] = t
	tries := repetitions(n)
	if len(tries) > 0 {
		t.Tries, n = len(tries), tries[len(tries)-1]
	}
	if t.Result != "Expected Failure" { // the test said it would fail, and it did
		t.Failures = failures(n)
	}
}

func repetitions(n node) []node {
	var out []node
	for _, c := range n.Children {
		if c.Type == "Repetition" {
			out = append(out, c)
		} else {
			out = append(out, repetitions(c)...)
		}
	}
	return out
}

func failures(n node) []string {
	var out []string
	for _, c := range n.Children {
		if c.Type == "Failure Message" {
			out = append(out, c.Name)
		} else {
			out = append(out, failures(c)...)
		}
	}
	return out
}

func readRecord(p string) (record, error) {
	var r record
	f, err := os.Open(p)
	if err != nil {
		return r, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxRecord+1))
	if err != nil {
		return r, err
	}
	if len(b) > maxRecord {
		return r, fmt.Errorf("%s: a step saw something of more than %d bytes; see a smaller part of it", filepath.Base(p), maxRecord)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s: %w", filepath.Base(p), err)
	}
	if r.Proofstack != recordVersion {
		return r, fmt.Errorf("the tests recorded their steps as %q, and this proofstack reads %q; add the %s that this proofstack emits to the test target", r.Proofstack, recordVersion, Helper)
	}
	return r, nil
}

func readJSON(p string, into any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if err := json.NewDecoder(bytes.NewReader(b)).Decode(into); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(p), err)
	}
	return nil
}

// at is a saved file's path from the test folder.
func at(f file) string { return path.Join(Results, "attachments", f.Name) }

// Package replay records what a Go service did for each request a plan
// sent, by stepping it under Delve, and reads the recording back.
//
// A recording is proofstack.replay/v1: for each request, the stops (function,
// file, line, values) in the order the code ran them, and the source lines
// around them. See docs/replay/design.md.
package replay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/schema"
)

// Schema is the version string every replay document carries.
const Schema = "proofstack.replay/v1"

// Replay is one service's recording for one run.
type Replay struct {
	Schema  string `json:"schema"`
	Service string `json:"service"`
	Module  string `json:"module"`
	// Root is the absolute folder, on the machine that recorded, that
	// stops' files are relative to. Pages use it to open a file in an editor.
	Root     string             `json:"root,omitempty"`
	Requests []Request          `json:"requests"`
	Sources  map[string]*Source `json:"sources,omitempty"`
	// Note says what went wrong with the recording as a whole, in words.
	Note string `json:"note,omitempty"`
}

// Matched-by values: how a request was tied to its plan step.
const (
	ByHeader = "header"
	ByPath   = "path"
)

// Kinds of recording: an HTTP request, or a message a consumer function
// was handed (--replay-entry).
const (
	KindHTTP    = "http"
	KindMessage = "message"
)

// Request is one request the service handled, and the code it ran.
type Request struct {
	Seq int `json:"seq"`
	// Kind is KindMessage for a recording that started at a consumer
	// function; empty for an HTTP request.
	Kind string `json:"kind,omitempty"`
	// Entry is the consumer function a message recording started at.
	Entry string `json:"entry,omitempty"`
	// Topic is the topic a message came from, when the message says.
	Topic string `json:"topic,omitempty"`
	// TraceID is the W3C trace ID the request or message carried in its
	// traceparent, which links it to the other hops of the same request.
	TraceID    string    `json:"trace_id,omitempty"`
	Step       string    `json:"step,omitempty"`
	MatchedBy  string    `json:"matched_by,omitempty"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	StartedAt  time.Time `json:"started_at"`
	DurationMs int64     `json:"duration_ms"`
	Stops      []Stop    `json:"stops"`
	Truncated  bool      `json:"truncated,omitempty"`
	// Note says why the recording was cut short, in words.
	Note string `json:"note,omitempty"`
	// StepHeader is the Proofstack-Step header the request carried, if any.
	StepHeader string `json:"-"`
}

// Stop is one line the request's goroutine stopped on.
type Stop struct {
	N     int    `json:"n"`
	Func  string `json:"func"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	Depth int    `json:"depth"`
	Vars  []Var  `json:"vars,omitempty"`
}

// Var is one argument or local in scope, rendered and masked.
type Var struct {
	Name   string `json:"name"`
	Type   string `json:"type,omitempty"`
	Value  string `json:"value"`
	Arg    bool   `json:"arg,omitempty"`
	Masked bool   `json:"masked,omitempty"`
}

// Source is a window of one file's lines: First is the line number of
// Lines[0]. Lines outside the window are empty strings when windows merge.
type Source struct {
	First int      `json:"first"`
	Lines []string `json:"lines"`
}

// Read loads a replay file.
func Read(path string) (*Replay, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Replay
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Schema != Schema {
		return nil, fmt.Errorf("%s: schema is %q, want %q", path, r.Schema, Schema)
	}
	return &r, nil
}

// Write saves a replay file, making its folder.
func Write(path string, r *Replay) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Find returns the request with the given seq.
func (r *Replay) Find(seq int) *Request {
	for i := range r.Requests {
		if r.Requests[i].Seq == seq {
			return &r.Requests[i]
		}
	}
	return nil
}

// Check finds what the schema can't: repeated request numbers and stops
// out of order.
func Check(r *Replay) []schema.Error {
	var errs []schema.Error
	seen := map[int]bool{}
	for i, req := range r.Requests {
		if seen[req.Seq] {
			errs = append(errs, schema.Error{Path: fmt.Sprintf("$.requests[%d].seq", i), Message: fmt.Sprintf("seq %d is used twice", req.Seq), Fix: "number requests 1, 2, 3 in the order they came"})
		}
		seen[req.Seq] = true
		for j, s := range req.Stops {
			if s.N != j {
				errs = append(errs, schema.Error{Path: fmt.Sprintf("$.requests[%d].stops[%d].n", i, j), Message: fmt.Sprintf("stop %d has n %d", j, s.N), Fix: "number stops 0, 1, 2 in the order they ran"})
				break
			}
		}
	}
	return errs
}

// Remask hides secret values the recorder didn't know when it ran, such as
// a token a test captured, in the paths, values and source lines.
func Remask(r *Replay, m *run.Masker) {
	if r == nil || m == nil {
		return
	}
	for i := range r.Requests {
		req := &r.Requests[i]
		req.Path = m.Text(req.Path)
		for j := range req.Stops {
			for k := range req.Stops[j].Vars {
				v := &req.Stops[j].Vars[k]
				masked := m.Text(v.Value)
				if cut, ok := strings.CutSuffix(masked, "…"); ok {
					masked = m.Cut(cut) + "…" // the cut may have split a secret
				}
				if masked != v.Value {
					v.Value, v.Masked = masked, true
				}
			}
		}
	}
	for _, src := range r.Sources {
		for i, l := range src.Lines {
			src.Lines[i] = m.Exact(l)
		}
	}
}

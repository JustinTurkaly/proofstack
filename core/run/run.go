// Package run is the Run IR: what happened when a plan ran.
package run

import (
	"encoding/json"
	"time"
)

// Schema is the version string every Run IR document carries.
const Schema = "proofstack.run/v1"

// Statuses for runs, scenarios, steps and expects.
const (
	Passed  = "passed"
	Failed  = "failed"
	Skipped = "skipped"
	Errored = "errored"
)

// Report is one run of a plan.
type Report struct {
	Schema     string     `json:"schema"`
	Plan       PlanRef    `json:"plan"`
	Format     string     `json:"format"`
	Target     string     `json:"target,omitempty"`
	Commit     string     `json:"commit,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	DurationMs int64      `json:"duration_ms"`
	Status     string     `json:"status"`
	Summary    Summary    `json:"summary"`
	Scenarios  []Scenario `json:"scenarios"`
	// Recordings are walkthroughs of the run, kept beside it (run --record).
	Recordings []Recording `json:"recordings,omitempty"`
}

// Kinds of recording.
const (
	// RecordEvidence walks through the evidence page: the calls, their
	// responses and what they created. Any run can have one.
	RecordEvidence = "evidence"
	// RecordUI shows the product's own screens as the browser steps ran.
	RecordUI = "ui"
)

// Recording is one walkthrough of a run: a GIF, an MP4, or a folder of
// numbered screenshots (format png).
type Recording struct {
	Kind string `json:"kind"`
	// Scenario is the scenario it shows; empty when it shows the whole run.
	Scenario string `json:"scenario,omitempty"`
	Format   string `json:"format"`
	// Path is relative to the test folder. It is empty when the recording
	// was dropped, and Note says why.
	Path       string `json:"path,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	Frames     int    `json:"frames,omitempty"`
	// Note says when the recording was shortened or dropped, in words.
	Note string `json:"note,omitempty"`
}

// PlanRef names the plan that ran.
type PlanRef struct {
	Title  string `json:"title"`
	Hash   string `json:"hash,omitempty"`
	Ticket string `json:"ticket,omitempty"`
}

// Summary counts steps by status.
type Summary struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	Errored int `json:"errored"`
}

// Scenario is one scenario's result.
type Scenario struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Steps      []Step `json:"steps"`
}

// Step is one step's result.
type Step struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Status      string         `json:"status"`
	Tries       int            `json:"tries,omitempty"`
	DurationMs  int64          `json:"duration_ms"`
	Expects     []ExpectResult `json:"expects,omitempty"`
	Captures    []Captured     `json:"captures,omitempty"`
	Response    *Response      `json:"response,omitempty"`
	Query       *Query         `json:"query,omitempty"`
	Error       string         `json:"error,omitempty"`
	Attachments []Attachment   `json:"attachments,omitempty"`
	// Replay points at the recording of the code this step's request ran
	// (run --replay), kept beside the run.
	Replay *ReplayRef `json:"replay,omitempty"`
}

// ReplayRef is where a step's replay is: request Seq in a replay file.
type ReplayRef struct {
	Service string `json:"service"`
	// File is relative to the test folder.
	File  string `json:"file"`
	Seq   int    `json:"seq"`
	Stops int    `json:"stops"`
}

// ExpectResult is one check with what was expected and what came back.
type ExpectResult struct {
	Subject  string          `json:"subject"`
	Name     string          `json:"name,omitempty"`
	Path     string          `json:"path,omitempty"`
	Op       string          `json:"op"`
	Expected json.RawMessage `json:"expected,omitempty"`
	Actual   json.RawMessage `json:"actual,omitempty"`
	Status   string          `json:"status"`
	Message  string          `json:"message,omitempty"`
}

// Masked is what a secret value is replaced with, in a run and on its pages.
const Masked = "••••"

// Captured is a value a step saved. Secret values are masked.
type Captured struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Masked bool   `json:"masked,omitempty"`
}

// Response is what came back, size-capped and with secrets masked: an
// HTTP response, or a command's exit code and output.
type Response struct {
	Status    int    `json:"status,omitempty"`
	Headers   []Pair `json:"headers,omitempty"`
	Body      string `json:"body,omitempty"`
	ExitCode  *int   `json:"exit_code,omitempty"` // a cli step's exit code; 0 is kept
	Stdout    string `json:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Query is a sql step's query and what came back, size-capped and with
// secrets masked. Connection is the name of the var that held the
// connection string, never the string itself.
type Query struct {
	Connection string     `json:"connection"`
	Text       string     `json:"text"`
	Params     []string   `json:"params,omitempty"`
	Write      bool       `json:"write,omitempty"`
	Columns    []string   `json:"columns,omitempty"`
	Rows       [][]string `json:"rows,omitempty"`
	RowCount   int        `json:"row_count"`
	Truncated  bool       `json:"truncated,omitempty"`
}

// Null is how a sql NULL shows in Query.Rows.
const Null = "NULL"

// Pair is a name and value.
type Pair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Attachment is a file kept with the run, such as a trace or a screenshot.
type Attachment struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type,omitempty"`
}

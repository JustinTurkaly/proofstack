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
	Error       string         `json:"error,omitempty"`
	Attachments []Attachment   `json:"attachments,omitempty"`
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

// Response is what came back, size-capped and with secrets masked.
type Response struct {
	Status    int    `json:"status,omitempty"`
	Headers   []Pair `json:"headers,omitempty"`
	Body      string `json:"body,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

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

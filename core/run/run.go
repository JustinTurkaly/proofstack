// Package run is the Run IR: what happened when a plan ran.
package run

import (
	"encoding/json"
	"time"

	"github.com/JustinTurkaly/proofstack/core/mutate"
	"github.com/JustinTurkaly/proofstack/core/usage"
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
	// Environment is what the scenarios ran against, when Envstack
	// brought it up: one block for each environment the plan needed.
	Environment []Environment `json:"environment,omitempty"`
	// Usage is what the PR this run checks cost to build: model usage
	// from the agent's session logs and billable CI minutes (HONEY-238).
	Usage *usage.Record `json:"usage,omitempty"`
	// Mutation says how strongly the tests prove each requirement: which
	// deliberate changes to its code a linked test caught (HONEY-240).
	Mutation *mutate.Result `json:"mutation,omitempty"`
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
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Tries  int    `json:"tries,omitempty"`
	// WaitedMs is how long a step with eventually kept reading before it
	// passed or the time ran out.
	WaitedMs    int64          `json:"waited_ms,omitempty"`
	DurationMs  int64          `json:"duration_ms"`
	Expects     []ExpectResult `json:"expects,omitempty"`
	Captures    []Captured     `json:"captures,omitempty"`
	Response    *Response      `json:"response,omitempty"`
	Query       *Query         `json:"query,omitempty"`
	Live        *Live          `json:"live,omitempty"`
	Speed       *Speed         `json:"speed,omitempty"`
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
	// TraceID and Chain link the step to the same request's hops in the
	// other replayed services, in time order (replay phase 2).
	TraceID string     `json:"trace_id,omitempty"`
	Chain   []ChainHop `json:"chain,omitempty"`
}

// ChainHop is one hop of a request's chain: a request or message one
// service handled, at request Seq of its replay file.
type ChainHop struct {
	Service string `json:"service"`
	File    string `json:"file"`
	Seq     int    `json:"seq"`
	// Kind is "http" or "message"; Label says what came in, such as
	// "POST /orders" or "message on tea-orders".
	Kind  string `json:"kind"`
	Label string `json:"label"`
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
	// Store is the store a data step read (redis, aerospike, pulsar,
	// wiremock); a sql step's query leaves it out.
	Store      string     `json:"store,omitempty"`
	Connection string     `json:"connection"`
	Text       string     `json:"text"`
	Params     []string   `json:"params,omitempty"`
	Write      bool       `json:"write,omitempty"`
	Columns    []string   `json:"columns,omitempty"`
	Rows       [][]string `json:"rows,omitempty"`
	RowCount   int        `json:"row_count"`
	Truncated  bool       `json:"truncated,omitempty"`
}

// Live is what a live step's clients sent and heard since the live step
// before it, in order, size-capped and with secrets masked.
type Live struct {
	// Clients are every client of the scenario so far, in the order they
	// connected.
	Clients []string `json:"clients,omitempty"`
	// Earlier is how many messages the live steps before this one hold.
	Earlier   int       `json:"earlier,omitempty"`
	Messages  []Message `json:"messages,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	// InCall is the clients in a call: what they heard is measured, and how
	// it sounds is still for a person to judge.
	InCall []string `json:"in_call,omitempty"`
}

// Message is one message a client sent (dir out) or received (in), or one
// change to its connection (state).
type Message struct {
	AtMs   int64  `json:"at_ms"` // since the scenario began
	Client string `json:"client"`
	Conn   int    `json:"conn"` // 1 for the client's first connection, 2 after it reconnects
	Dir    string `json:"dir"`
	Topic  string `json:"topic,omitempty"`
	Event  string `json:"event,omitempty"`
	// ReplyTo is the event an answer answers.
	ReplyTo string `json:"reply_to,omitempty"`
	Body    string `json:"body,omitempty"`
	Cut     bool   `json:"cut,omitempty"`
}

// Speed is what a speed step measured. Times are in milliseconds.
type Speed struct {
	Samples     int          `json:"samples"` // in each round
	Warmup      int          `json:"warmup,omitempty"`
	Concurrency int          `json:"concurrency,omitempty"`
	Rounds      []SpeedRound `json:"rounds,omitempty"`
	// Noisy says the rounds didn't agree about a limit: some held it and
	// some broke it. The middle round decided.
	Noisy      bool   `json:"noisy,omitempty"`
	FirstError string `json:"first_error,omitempty"`
}

// SpeedRound is one round's numbers. A percentile the round had too few
// good samples for is left out.
type SpeedRound struct {
	P50       *float64 `json:"p50,omitempty"`
	P95       *float64 `json:"p95,omitempty"`
	P99       *float64 `json:"p99,omitempty"`
	Mean      *float64 `json:"mean,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	PerSecond float64  `json:"per_second"`
	ErrorRate float64  `json:"error_rate"` // 0 to 1
	Errors    int      `json:"errors"`
}

// Value is a round's number for a check's subject, if it has one.
func (r SpeedRound) Value(subject string) (float64, bool) {
	p := map[string]*float64{"p50": r.P50, "p95": r.P95, "p99": r.P99, "mean": r.Mean, "max": r.Max,
		"per_second": &r.PerSecond, "error_rate": &r.ErrorRate}[subject]
	if p == nil {
		return 0, false
	}
	return *p, true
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

// Environment is what one group of a run's scenarios ran against, when
// Envstack brought it up for the plan.
type Environment struct {
	Scenarios []string `json:"scenarios"`
	Stack     string   `json:"stack,omitempty"`
	Instance  string   `json:"instance"`
	// Source is the plan's requires block or the profile that chose the
	// parts and their modes.
	Source string `json:"source,omitempty"`
	// Started says Envstack started or restarted the instance for this
	// run, and Why says why (or why not).
	Started bool      `json:"started"`
	Why     string    `json:"why,omitempty"`
	Parts   []EnvPart `json:"parts,omitempty"`
	Commit  string    `json:"commit,omitempty"`
	Dirty   bool      `json:"dirty,omitempty"`
	Data    *EnvData  `json:"data,omitempty"`
	Healthy bool      `json:"healthy"`
	// Health is Envstack's health report from the start of the run.
	Health json.RawMessage `json:"health,omitempty"`
	// Changes are the parts and surfaces whose health was different when
	// it was checked again after the scenarios ran.
	Changes []HealthChange `json:"changes,omitempty"`
}

// EnvPart is one part of the stack: a dependency or a service, how it
// ran (real, mock or stub) and, for a container, its exact image.
type EnvPart struct {
	Name    string `json:"name"`
	Kind    string `json:"kind,omitempty"`
	Mode    string `json:"mode"`
	Reason  string `json:"reason,omitempty"`
	Image   string `json:"image,omitempty"`
	ImageID string `json:"image_id,omitempty"`
}

// EnvData is the data a run's stores held at its start.
type EnvData struct {
	// Action is what Envstack did to the stores: loaded, reset or none.
	Action  string  `json:"action"`
	Dataset string  `json:"dataset,omitempty"`
	Seed    *uint64 `json:"seed,omitempty"`
	// Hash is a hash of every factory and dataset file the stack has.
	Hash string `json:"hash,omitempty"`
}

// HealthChange is one part or surface whose health changed during a run.
type HealthChange struct {
	Part string `json:"part"`
	From string `json:"from"`
	To   string `json:"to"`
	// At is when the change was seen: the check after the scenarios ran.
	At time.Time `json:"at"`
}

// Package plan is the Plan IR: what the tests will do, typed enough to
// emit native test files from and to render as a plan page.
package plan

import (
	"encoding/json"
	"regexp"
)

// Schema is the version string every Plan IR document carries.
const Schema = "proofstack.plan/v1"

// Step kinds.
const (
	KindHTTP   = "http"
	KindUI     = "ui"
	KindCLI    = "cli"
	KindWait   = "wait"
	KindNative = "native"
	KindSQL    = "sql"
	KindSeed   = "seed"
	KindData   = "data"
	KindLive   = "live"
	KindSpeed  = "speed"
	KindApp    = "app"
)

// Own says whether Proofstack runs a step of this kind itself, between the
// back end's segments: sql, seed, data, live and speed steps.
func Own(kind string) bool {
	switch kind {
	case KindSQL, KindSeed, KindData, KindLive, KindSpeed:
		return true
	}
	return false
}

// Plan is a test plan: scenarios made of typed steps.
type Plan struct {
	Schema string  `json:"schema"`
	Title  string  `json:"title"`
	Ticket string  `json:"ticket,omitempty"`
	Spec   string  `json:"spec,omitempty"` // path of the spec it was planned from
	Target *Target `json:"target,omitempty"`
	Vars   []Var   `json:"vars,omitempty"`
	// Requires is the environment the plan runs in. proofstack run asks
	// Envstack to bring it up before the first step.
	Requires *Requires `json:"requires,omitempty"`
	// Blocks are named setup steps that scenarios share (see Expand).
	Blocks    []Block    `json:"blocks,omitempty"`
	Scenarios []Scenario `json:"scenarios"`
	// Groups say which steps came from which setup block. Expand writes
	// them; nobody writes them by hand.
	Groups []Group `json:"groups,omitempty"`
}

// Target is what the tests run against.
type Target struct {
	BaseURL string `json:"base_url,omitempty"`
}

// Var is a variable the tests use. Secret values are never written to
// pages or reports.
type Var struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Secret bool   `json:"secret,omitempty"`
}

// Scenario is one end-to-end case, usually one native test file.
type Scenario struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Summary string   `json:"summary,omitempty"`
	Covers  []string `json:"covers,omitempty"`
	// Critical marks a scenario a recorded walkthrough slows down on.
	Critical bool    `json:"critical,omitempty"`
	Source   *Source `json:"source,omitempty"`
	// Setup names the setup blocks that run, in order, before Steps.
	Setup []Use `json:"setup,omitempty"`
	// Requires changes the plan's environment for this scenario: its
	// modes are laid over the plan's, and a dataset replaces the plan's.
	Requires *Requires `json:"requires,omitempty"`
	Steps    []Step    `json:"steps"`
}

// Requires is the environment a plan needs, in the shape Envstack's
// ensure reads: the services under test, modes that differ from the
// stack's defaults, the dataset and the surfaces to check.
type Requires struct {
	Stack     string            `json:"stack,omitempty"`
	Profile   string            `json:"profile,omitempty"`
	UnderTest any               `json:"under_test,omitempty"` // "all" or a list of names
	Modes     map[string]string `json:"modes,omitempty"`
	Dataset   string            `json:"dataset,omitempty"`
	Surfaces  []string          `json:"surfaces,omitempty"`
}

// For is the environment scenario sc runs in: the plan's, with the
// scenario's modes laid over it and its dataset in place of the plan's.
// It's nil when the plan has no requires block.
func (p *Plan) For(sc *Scenario) *Requires {
	return MergeRequires(p.Requires, sc.Requires)
}

// MergeRequires lays a scenario's requires over the plan's.
func MergeRequires(base, over *Requires) *Requires {
	if base == nil {
		if over == nil {
			return nil
		}
		r := *over
		return &r
	}
	r := *base
	if over == nil {
		return &r
	}
	if len(over.Modes) > 0 {
		r.Modes = map[string]string{}
		for k, v := range base.Modes {
			r.Modes[k] = v
		}
		for k, v := range over.Modes {
			r.Modes[k] = v
		}
	}
	if over.Dataset != "" {
		r.Dataset = over.Dataset
	}
	if over.UnderTest != nil {
		r.UnderTest = over.UnderTest
	}
	if len(over.Surfaces) > 0 {
		r.Surfaces = over.Surfaces
	}
	return &r
}

// Source points at where a scenario or step lives in a native file.
type Source struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// Step is one action and what it should produce. Kind says which of
// Request, UI, CLI, Wait, Native, SQL, Seed, Data, Live or Speed is set.
type Step struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Covers []string `json:"covers,omitempty"`
	// Critical marks a step a recorded walkthrough stops on and opens.
	Critical bool      `json:"critical,omitempty"`
	Request  *Request  `json:"request,omitempty"`
	UI       *UI       `json:"ui,omitempty"`
	CLI      *CLI      `json:"cli,omitempty"`
	Wait     *Wait     `json:"wait,omitempty"`
	Native   *Native   `json:"native,omitempty"`
	SQL      *SQL      `json:"sql,omitempty"`
	Seed     *Seed     `json:"seed,omitempty"`
	Data     *Data     `json:"data,omitempty"`
	Live     *Live     `json:"live,omitempty"`
	Speed    *Speed    `json:"speed,omitempty"`
	App      *App      `json:"app,omitempty"`
	Expect   []Expect  `json:"expect,omitempty"`
	Capture  []Capture `json:"capture,omitempty"`
	Retry    *Retry    `json:"retry,omitempty"`
	// Eventually reads again until a sql or data step passes or the time
	// runs out.
	Eventually *Eventually `json:"eventually,omitempty"`
	Source     *Source     `json:"source,omitempty"`
}

// Pair is a name and value, kept in order (headers can repeat).
type Pair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Request is an HTTP request.
type Request struct {
	Method  string `json:"method"`
	URL     string `json:"url"`
	Headers []Pair `json:"headers,omitempty"`
	Query   []Pair `json:"query,omitempty"`
	Body    *Body  `json:"body,omitempty"`
}

// Body is a request body: JSON or plain text.
type Body struct {
	JSON json.RawMessage `json:"json,omitempty"`
	Text string          `json:"text,omitempty"`
}

// UI is a browser action.
type UI struct {
	Action string    `json:"action"` // goto, click, fill, select, press
	Target *UITarget `json:"target,omitempty"`
	Value  string    `json:"value,omitempty"`
	URL    string    `json:"url,omitempty"`
}

// UITarget finds an element the way a person would: by role and name,
// by visible text, or by test id.
type UITarget struct {
	Role   string `json:"role,omitempty"`
	Name   string `json:"name,omitempty"`
	Text   string `json:"text,omitempty"`
	TestID string `json:"test_id,omitempty"`
}

// CLI is a command to run.
type CLI struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Env     []Pair   `json:"env,omitempty"`
	Dir     string   `json:"dir,omitempty"`
}

// Wait repeats another step until this step's expects pass.
type Wait struct {
	Step       string `json:"step"`
	TimeoutMs  int    `json:"timeout_ms"`
	IntervalMs int    `json:"interval_ms,omitempty"`
}

// Native is raw code for one back end, for what the typed fields can't say.
type Native struct {
	Format string `json:"format"`
	Code   string `json:"code"`
}

// App is a step of a native app's own UI test. The test, written in Swift,
// drives the app and records what each step saw; the step's checks, on
// subject shown, hold that to the plan.
type App struct {
	// Test is the test that takes the step, as Class/method.
	Test string `json:"test"`
}

// ConnectionName is what SQL.Connection may hold: a var's name, never a
// connection string.
var ConnectionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// SQL is a database query, usually run after an API call to prove what it
// wrote. Connection names a var or an environment variable that holds the
// connection string; the string itself is never written in a plan, a run
// or a page. Params fill $1, $2 and so on, and may use {{vars}}; the query
// itself is never templated. The query runs read-only unless Write is set.
type SQL struct {
	Connection string            `json:"connection"`
	Query      string            `json:"query"`
	Params     []json.RawMessage `json:"params,omitempty"`
	Write      bool              `json:"write,omitempty"`
}

// Seed makes the data a scenario needs through Envstack, between the
// other steps: records from a factory (envstack data make), or a whole
// dataset (envstack data load). Proofstack runs it itself. The made
// record's fields become vars for later steps: {{AS_FIELD}}, where AS is
// As, or the factory's name. With Count above 1 they are {{AS_N_FIELD}},
// from 1, and {{AS_count}} says how many were made.
type Seed struct {
	// Factory is a factory's name, with traits after a colon:
	// draft:submitted,paused.
	Factory string `json:"factory,omitempty"`
	Count   int    `json:"count,omitempty"`
	// Set gives fields their values; a value may use {{vars}}.
	Set     []Pair `json:"set,omitempty"`
	As      string `json:"as,omitempty"`
	Dataset string `json:"dataset,omitempty"`
}

// Data stores a data step reads.
const (
	StoreRedis     = "redis"
	StoreAerospike = "aerospike"
	StorePulsar    = "pulsar"
	StoreWireMock  = "wiremock"
)

// RedisReads are the Redis commands a data step may send, with how many
// words each takes, the command's name included.
var RedisReads = map[string]int{"GET": 2, "HGET": 3, "HGETALL": 2, "SMEMBERS": 2, "LRANGE": 4, "ZRANGE": 4, "SCAN": 2}

// Stores lists the stores a data step reads, in the order docs name them.
var Stores = []string{StoreRedis, StoreAerospike, StorePulsar, StoreWireMock}

// Data reads a store other than Postgres after a test, in the store's own
// words, and checks the records it finds as a sql step checks rows: with
// row_count, row and column. Connection names a var or environment
// variable that holds the store's address (redis://, aerospike://, the
// Pulsar broker's http:// admin address, WireMock's http:// address); the
// address itself is never written in a plan. Only reads are sent.
//
//   - redis: Command is one read: GET, HGET, HGETALL, SMEMBERS, LRANGE,
//     ZRANGE, or SCAN with a key pattern, which reads every matching key.
//   - aerospike: Namespace and Set, and Key to look one record up; with no
//     Key the set is scanned.
//   - pulsar: Topic, read from its earliest message.
//   - wiremock: the requests WireMock received, matched by Method and Path.
//
// Where keeps only the records whose field equals the value; a field may
// be a dotted path into a JSON value (body.campaign.id). Values may use
// {{vars}} in Command, Key, Topic, Path and Where.
type Data struct {
	Store      string   `json:"store"`
	Connection string   `json:"connection"`
	Command    []string `json:"command,omitempty"`
	Namespace  string   `json:"namespace,omitempty"`
	Set        string   `json:"set,omitempty"`
	Key        string   `json:"key,omitempty"`
	Topic      string   `json:"topic,omitempty"`
	Method     string   `json:"method,omitempty"`
	Path       string   `json:"path,omitempty"`
	Where      []Pair   `json:"where,omitempty"`
}

// Protocols a live client speaks.
const (
	// ProtocolPhoenix is Phoenix channels, version 2 of its JSON messages:
	// clients join topics, and the server answers each push.
	ProtocolPhoenix = "phoenix"
	// ProtocolLiveKit is a call on a LiveKit server: clients are its
	// participants. A driver speaks it (see core/live).
	ProtocolLiveKit = "livekit"
)

// Driven says whether a separate program speaks the protocol.
func Driven(protocol string) bool { return protocol == ProtocolLiveKit }

// Things a live step's action does.
const (
	DoOpen  = "open"  // connect a client; again after a close or drop, reconnect it
	DoJoin  = "join"  // join a Phoenix topic and wait for the answer
	DoLeave = "leave" // leave a Phoenix topic and wait for the answer
	DoSend  = "send"  // send a message
	DoPlay  = "play"  // play a test tone in a call
	DoClose = "close" // close the connection the polite way
	DoDrop  = "drop"  // cut the connection with no goodbye, as a lost network does
)

// Live drives one or more WebSocket clients and checks what each was told.
// Clients are named, and stay connected from step to step until the
// scenario ends, so an http step can post something and the next live step
// can check who heard it.
//
// Every message sent and received since the scenario began is a record the
// step's checks see as rows, with the fields client, conn (1 for a client's
// first connection, 2 after it reconnects), dir (in, out or state), topic,
// event, reply_to and payload. State records say what happened to a
// connection: opened, refused, joined, join_refused, left, closed, dropped.
// In a call, what a participant noticed is dir in, with payload.who: joined,
// left, heard (payload.tone for a test tone), quiet, caption, text and data.
type Live struct {
	Actions []LiveAction `json:"actions,omitempty"`
	// ListenMs keeps listening this long before the checks run, which is
	// how a step proves that something did not arrive.
	ListenMs int `json:"listen_ms,omitempty"`
	// TimeoutMs is how long to wait for each answer, and for the checks to
	// pass. DefaultLiveTimeoutMs when it isn't set.
	TimeoutMs int `json:"timeout_ms,omitempty"`
}

// DefaultLiveTimeoutMs is how long a live step waits when it doesn't say.
const DefaultLiveTimeoutMs = 5000

// LiveAction is one thing a live step does with one client. URL, Protocol,
// Headers and Query go with open; Topic with join, leave and send; Event
// with a Phoenix send; Payload (JSON) with join and send, or Text with a
// send of plain text. Strings may use {{vars}}.
type LiveAction struct {
	Do       string          `json:"do"`
	Client   string          `json:"client"`
	URL      string          `json:"url,omitempty"`
	Protocol string          `json:"protocol,omitempty"`
	Headers  []Pair          `json:"headers,omitempty"`
	Query    []Pair          `json:"query,omitempty"`
	Topic    string          `json:"topic,omitempty"`
	Event    string          `json:"event,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	Text     string          `json:"text,omitempty"`
	Tone     int             `json:"tone,omitempty"` // for play, in Hz
	Ms       int             `json:"ms,omitempty"`   // how long to play it
}

// DefaultToneMs is how long a tone plays when the action doesn't say.
const DefaultToneMs = 1000

// Speed measures one thing many times, in rounds, and holds the numbers to
// the step's checks. Exactly one of Request, Command, Start and Message
// says what. Each check is judged on the middle round, so one bad round on
// a busy machine can't fail a step and one lucky round can't pass it.
// {{sample}} is the sample's own number, for a body that must differ.
type Speed struct {
	Request *Request      `json:"request,omitempty"` // an HTTP request, to the end of its answer
	Command *CLI          `json:"command,omitempty"` // a command, start to exit
	Start   *Start        `json:"start,omitempty"`   // a program's start-up, launch to ready
	Message *SpeedMessage `json:"message,omitempty"` // a live message, from the send to every listener
	// Samples is how many are measured in each round; Rounds is how many
	// rounds, an odd number; Warmup is how many run first and don't count.
	Samples int `json:"samples,omitempty"`
	Rounds  int `json:"rounds,omitempty"`
	Warmup  int `json:"warmup,omitempty"`
	// Concurrency is how many requests or commands run at once.
	Concurrency int `json:"concurrency,omitempty"`
	// TimeoutMs caps one sample.
	TimeoutMs int `json:"timeout_ms,omitempty"`
}

// What a speed step does when it doesn't say.
const (
	DefaultSamples        = 20
	DefaultRounds         = 3
	DefaultSpeedTimeoutMs = 10_000
)

// Defaults fills in what a speed step leaves out.
func (s Speed) Defaults() Speed {
	if s.Samples == 0 {
		s.Samples = DefaultSamples
	}
	if s.Rounds == 0 {
		s.Rounds = DefaultRounds
	}
	if s.Concurrency == 0 {
		s.Concurrency = 1
	}
	if s.TimeoutMs == 0 {
		s.TimeoutMs = DefaultSpeedTimeoutMs
	}
	return s
}

// Start is a program whose start-up is measured: from its launch until
// ReadyURL answers without a server error, or its output holds ReadyOutput.
// The program is stopped after each sample.
type Start struct {
	Command     string   `json:"command"`
	Args        []string `json:"args,omitempty"`
	Env         []Pair   `json:"env,omitempty"`
	Dir         string   `json:"dir,omitempty"`
	ReadyURL    string   `json:"ready_url,omitempty"`
	ReadyOutput string   `json:"ready_output,omitempty"`
}

// CLI is the program as a command.
func (s Start) CLI() CLI { return CLI{Command: s.Command, Args: s.Args, Env: s.Env, Dir: s.Dir} }

// SpeedMessage is a message one live client sends and others must hear.
// Client, Topic, Event and Payload (or Text) are as in a live send; Match
// is the fields of the row that shows it arrived, at each client in To.
type SpeedMessage struct {
	Client  string                     `json:"client"`
	Topic   string                     `json:"topic,omitempty"`
	Event   string                     `json:"event,omitempty"`
	Payload json.RawMessage            `json:"payload,omitempty"`
	Text    string                     `json:"text,omitempty"`
	To      []string                   `json:"to"`
	Match   map[string]json.RawMessage `json:"match"`
}

// Action is the message as a live send.
func (m SpeedMessage) Action() LiveAction {
	return LiveAction{Do: DoSend, Client: m.Client, Topic: m.Topic, Event: m.Event, Payload: m.Payload, Text: m.Text}
}

// SpeedSubjects are what a speed step's checks look at. Times are in
// milliseconds; error_rate is from 0 to 1; per_second counts good samples.
var SpeedSubjects = []string{"p50", "p95", "p99", "mean", "max", "error_rate", "per_second"}

// SpeedOps are the checks a speed step takes.
var SpeedOps = []string{"less_than", "at_most", "greater_than", "at_least"}

// SamplesFor is how many samples a round needs before a subject means
// anything: with fewer, a 95th percentile is only the slowest one.
var SamplesFor = map[string]int{"p95": 20, "p99": 100}

// SeedName is what Seed.As may hold, so the vars it names are usable.
var SeedName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Expect is one check: subject, operator and value.
type Expect struct {
	Subject string          `json:"subject"`          // status, header, json, text, element, exit_code, stdout, stderr, duration, rows, row_count, row, column, p50 and the other SpeedSubjects, shown, native
	Name    string          `json:"name,omitempty"`   // header name, or what an app step saw
	Path    string          `json:"path,omitempty"`   // JSONPath for json, selector for element
	Row     *int            `json:"row,omitempty"`    // a sql row, from 0
	Column  string          `json:"column,omitempty"` // a sql column: one cell of a row, or every value in it
	Op      string          `json:"op"`
	Value   json.RawMessage `json:"value,omitempty"`
	Not     bool            `json:"not,omitempty"`
	Raw     string          `json:"raw,omitempty"` // the native check, when subject or op is native
	// Where narrows the rows a rows check looks at to those whose fields
	// equal these values (dotted paths reach into JSON).
	Where map[string]json.RawMessage `json:"where,omitempty"`
}

// RowsOps are the checks on subject rows, the rows of a sql or data step:
// match (some row holds these fields), in_order (rows holding each of these
// come one after another, others may stand between), exists, absent, count,
// is_empty.
var RowsOps = []string{"match", "in_order", "exists", "absent", "count", "is_empty"}

// Capture saves a value from a step for later steps.
type Capture struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Path    string `json:"path,omitempty"`
	Row     *int   `json:"row,omitempty"`    // a sql row, from 0
	Column  string `json:"column,omitempty"` // a sql column
	Raw     string `json:"raw,omitempty"`
	// Where narrows the rows a capture reads from, as it does for a check.
	Where map[string]json.RawMessage `json:"where,omitempty"`
}

// Eventually reads a sql or data step again until it passes or TimeoutMs
// runs out, for data that lands a moment after the request that wrote it.
type Eventually struct {
	TimeoutMs  int `json:"timeout_ms"`
	IntervalMs int `json:"interval_ms,omitempty"`
}

// Retry repeats a step until its expects pass.
type Retry struct {
	Count      int `json:"count"`
	IntervalMs int `json:"interval_ms,omitempty"`
}

// Package spec is the Spec IR: what should be true, still in words.
// Front ends (EARS, Gherkin, ...) read their files into a Doc.
package spec

// Schema is the version string every Spec IR document carries.
const Schema = "proofstack.spec/v1"

// Doc is one requirements document after a front end has read it.
type Doc struct {
	Schema       string        `json:"schema"`
	Source       Source        `json:"source"`
	Title        string        `json:"title,omitempty"`
	Requirements []Requirement `json:"requirements,omitempty"`
	Scenarios    []Scenario    `json:"scenarios,omitempty"`
	Issues       []Issue       `json:"issues,omitempty"`
}

// Issue is something a front end read but couldn't fully understand, such
// as a requirement that matches no EARS pattern. Nothing is dropped: the
// requirement is still in the document, and the issue says how to fix it.
type Issue struct {
	Line    int    `json:"line,omitempty"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// Source says which format and file the document was read from.
type Source struct {
	Format string `json:"format"`
	Path   string `json:"path,omitempty"`
}

// Requirement is one requirement, such as an EARS sentence.
type Requirement struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern,omitempty"` // EARS: ubiquitous, event, state, unwanted, optional, complex; empty if none
	Text    string `json:"text"`
	Parts   *Parts `json:"parts,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// Parts are the clauses of an EARS requirement.
type Parts struct {
	Precondition string `json:"precondition,omitempty"` // While ...
	Trigger      string `json:"trigger,omitempty"`      // When ...
	Condition    string `json:"condition,omitempty"`    // If ... (unwanted behavior)
	Feature      string `json:"feature,omitempty"`      // Where ... (optional feature)
	System       string `json:"system,omitempty"`       // the ... shall
	Response     string `json:"response,omitempty"`     // what it shall do
}

// EARS patterns.
const (
	Ubiquitous = "ubiquitous"
	Event      = "event"
	State      = "state"
	Unwanted   = "unwanted"
	Optional   = "optional"
	Complex    = "complex"
)

// Format reads and writes one requirements format, such as EARS.
type Format interface {
	Name() string
	Detect(path string) bool
	Read(paths []string) (*Doc, error)
	Write(d *Doc) ([]byte, error)
}

// Scenario is an example in prose, such as a Gherkin scenario.
type Scenario struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Covers []string `json:"covers,omitempty"`
	Given  []string `json:"given,omitempty"`
	When   []string `json:"when,omitempty"`
	Then   []string `json:"then,omitempty"`
	Line   int      `json:"line,omitempty"`
}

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
}

// Source says which format and file the document was read from.
type Source struct {
	Format string `json:"format"`
	Path   string `json:"path,omitempty"`
}

// Requirement is one requirement, such as an EARS sentence.
type Requirement struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern,omitempty"` // EARS: ubiquitous, event, state, unwanted, optional, complex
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

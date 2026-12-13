package gherkin

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/formats/spec/ears"
)

const sample = `@REQ-9
Feature: Campaign pausing

  Background:
    Given an advertiser exists

  @SC-1
  Scenario: Pause from the feature
    When I pause a campaign
    Then it is paused

  Rule: Paused campaigns stop spending

    Background:
      And a running campaign

    @SC-2 @REQ-9
    Scenario: Pause stops spend
      When I pause it
      * the clock moves an hour
      Then spend stays the same
      But the campaign still exists

  @REQ-4
  Rule: When a campaign is resumed, the API shall start spending again.

    @SC-3
    Scenario Outline: Resume with budget <budget>
      When I resume with a budget of <budget>
      Then I get <status>

      Examples:
        | budget | status |
        | 100    | 200    |
        | 0      | 422    |

    Scenario Outline: Same title for every row
      When I send <n>
        | key | value |
        | n   | <n>   |

      Examples:
        | n |
        | 1 |

    Scenario: No steps yet
`

func TestParse(t *testing.T) {
	d, err := Parse([]byte(sample), "sample.feature")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Campaign pausing" || d.Source.Format != "gherkin" {
		t.Errorf("title %q, format %q", d.Title, d.Source.Format)
	}

	// R2: the tagged Feature, an untagged Rule (gets the next free REQ id)
	// and a tagged Rule, in file order.
	var reqs []string
	for _, r := range d.Requirements {
		reqs = append(reqs, r.ID+" "+r.Pattern+" "+r.Text)
	}
	want := []string{
		"REQ-9  Campaign pausing",
		"REQ-10  Paused campaigns stop spending",
		"REQ-4 event When a campaign is resumed, the API shall start spending again.",
	}
	if !reflect.DeepEqual(reqs, want) {
		t.Errorf("requirements:\n got %q\nwant %q", reqs, want)
	}

	byID := map[string]spec.Scenario{}
	var ids []string
	for _, sc := range d.Scenarios {
		byID[sc.ID] = sc
		ids = append(ids, sc.ID)
	}
	// R1 and R3: one scenario per scenario and per example row.
	wantIDs := []string{"SC-1", "SC-2", "SC-3.1", "SC-3.2", "SC-4.1", "SC-5"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("scenario ids %q, want %q", ids, wantIDs)
	}

	sc1 := byID["SC-1"]
	if !reflect.DeepEqual(sc1.Covers, []string{"REQ-9"}) || !reflect.DeepEqual(sc1.Given, []string{"an advertiser exists"}) {
		t.Errorf("SC-1: %+v", sc1)
	}
	// Both backgrounds come first; And and * follow the step before; a tag
	// naming the Feature's requirement adds it to covers.
	sc2 := byID["SC-2"]
	if !reflect.DeepEqual(sc2.Covers, []string{"REQ-10", "REQ-9"}) ||
		!reflect.DeepEqual(sc2.Given, []string{"an advertiser exists", "a running campaign"}) ||
		!reflect.DeepEqual(sc2.When, []string{"I pause it", "the clock moves an hour"}) ||
		!reflect.DeepEqual(sc2.Then, []string{"spend stays the same", "the campaign still exists"}) {
		t.Errorf("SC-2: %+v", sc2)
	}
	sc32 := byID["SC-3.2"]
	if sc32.Title != "Resume with budget 0" || !reflect.DeepEqual(sc32.When, []string{"I resume with a budget of 0"}) ||
		!reflect.DeepEqual(sc32.Then, []string{"I get 422"}) || !reflect.DeepEqual(sc32.Covers, []string{"REQ-4"}) {
		t.Errorf("SC-3.2: %+v", sc32)
	}
	// A title with no placeholders names its row; the data table stays on
	// the step's line, filled in too.
	sc41 := byID["SC-4.1"]
	if sc41.Title != "Same title for every row (n=1)" || !reflect.DeepEqual(sc41.When, []string{"I send 1 | key | value | | n | 1 |"}) {
		t.Errorf("SC-4.1: %+v", sc41)
	}

	// Untagged Rule and scenarios are issues with a tag to add.
	var issues []string
	for _, is := range d.Issues {
		issues = append(issues, is.ID+": "+is.Message)
	}
	wantIssues := []string{"REQ-10: rule has no id", "SC-4: scenario has no id", "SC-5: scenario has no id"}
	if !reflect.DeepEqual(issues, wantIssues) {
		t.Errorf("issues %q, want %q", issues, wantIssues)
	}

	b, _ := json.Marshal(d)
	if errs, err := core.Validate(b); err != nil || len(errs) > 0 {
		t.Errorf("Spec IR does not match its schema: %v %v", err, errs)
	}
}

func TestFeatureWithoutRules(t *testing.T) {
	d, err := Parse([]byte("Feature: Login\n  Scenario: ok\n    Given a user\n"), "f.feature")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Requirements) != 1 || d.Requirements[0].ID != "REQ-1" || d.Requirements[0].Text != "Login" {
		t.Fatalf("requirements %+v", d.Requirements)
	}
	if !reflect.DeepEqual(d.Scenarios[0].Covers, []string{"REQ-1"}) {
		t.Errorf("covers %v", d.Scenarios[0].Covers)
	}
}

func TestSyntaxErrors(t *testing.T) {
	cases := []struct {
		src       string
		line, col int
		says      string
	}{
		{"Feature: x\n  Scenario: a\n    Given b\n  junk here\n", 4, 3, `didn't expect "junk here" here`},
		{"not gherkin\n", 1, 1, "expected a tag, Feature:"},
		{"Feature: x\n  Scenario Outline: o\n    Given <a>\n    Examples:\n      | a |\n      | 1 | 2 |\n", 6, 7, "inconsistent cell count"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.src), "bad.feature")
		var se *spec.SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%q: got %v, want a syntax error", c.src, err)
			continue
		}
		if se.Line != c.line || se.Column != c.col || !strings.Contains(se.Message, c.says) || se.Path != "bad.feature" {
			t.Errorf("%q: got %+v, want %d:%d %q", c.src, se, c.line, c.col, c.says)
		}
	}
}

// R5: what Write produces reads back to the same Spec IR.
func TestRoundTrip(t *testing.T) {
	d, err := Parse([]byte(sample), "sample.feature")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Format{}.Write(d)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(out, "sample.feature")
	if err != nil {
		t.Fatalf("written file does not parse: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(strip(back), strip(d)) {
		t.Errorf("round trip changed the document\n%s\n got %+v\nwant %+v", out, strip(back), strip(d))
	}
	if len(back.Issues) != 0 {
		t.Errorf("written file has issues: %+v", back.Issues)
	}
}

// The campaign-sync example reads into the same Spec IR from EARS and from
// Gherkin.
func TestSameAsEARS(t *testing.T) {
	g, err := Format{}.Read([]string{"../../../examples/campaign-sync/spec.feature"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := ears.Format{}.Read([]string{"../../../examples/campaign-sync/spec.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Issues)+len(e.Issues) != 0 {
		t.Errorf("issues: gherkin %+v, ears %+v", g.Issues, e.Issues)
	}
	if !reflect.DeepEqual(strip(g), strip(e)) {
		t.Errorf("Gherkin and EARS differ\n got %+v\nwant %+v", strip(g), strip(e))
	}
}

func TestWriteRefusesLineBreaks(t *testing.T) {
	d := &spec.Doc{Requirements: []spec.Requirement{{ID: "REQ-1", Text: "two\nlines"}}}
	if _, err := (Format{}).Write(d); err == nil || !strings.Contains(err.Error(), "REQ-1") {
		t.Errorf("got %v, want an error naming REQ-1", err)
	}
}

// strip drops what is allowed to differ: where the document came from and
// the line numbers and issues.
func strip(d *spec.Doc) spec.Doc {
	c := *d
	c.Source, c.Issues = spec.Source{}, nil
	c.Requirements = append([]spec.Requirement(nil), d.Requirements...)
	for i := range c.Requirements {
		c.Requirements[i].Line = 0
	}
	c.Scenarios = append([]spec.Scenario(nil), d.Scenarios...)
	for i := range c.Scenarios {
		c.Scenarios[i].Line = 0
	}
	return c
}

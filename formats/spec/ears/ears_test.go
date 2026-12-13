package ears

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/spec"
)

func TestClassifyPatterns(t *testing.T) {
	cases := []struct {
		text, pattern string
		parts         spec.Parts
	}{
		{"The API shall log every request.", spec.Ubiquitous,
			spec.Parts{System: "The API", Response: "log every request"}},
		{"When a sync is requested, the API shall queue a job.", spec.Event,
			spec.Parts{Trigger: "a sync is requested", System: "the API", Response: "queue a job"}},
		{"While the partner is down, the API shall hold new jobs.", spec.State,
			spec.Parts{Precondition: "the partner is down", System: "the API", Response: "hold new jobs"}},
		{"If the budget is negative, then the API shall reject the request with 422.", spec.Unwanted,
			spec.Parts{Condition: "the budget is negative", System: "the API", Response: "reject the request with 422"}},
		{"Where dry-run mode is on, the API shall skip the partner call.", spec.Optional,
			spec.Parts{Feature: "dry-run mode is on", System: "the API", Response: "skip the partner call"}},
		{"While a job is running, when it is cancelled, the API shall stop it.", spec.Complex,
			spec.Parts{Precondition: "a job is running", Trigger: "it is cancelled", System: "the API", Response: "stop it"}},
		{"When a sync is requested for campaigns A, B and C, the API shall queue three jobs.", spec.Event,
			spec.Parts{Trigger: "a sync is requested for campaigns A, B and C", System: "the API", Response: "queue three jobs"}},
	}
	for _, c := range cases {
		pattern, parts, issue := Classify(c.text)
		if issue != nil {
			t.Errorf("%q: unexpected issue %+v", c.text, issue)
			continue
		}
		if pattern != c.pattern || !reflect.DeepEqual(*parts, c.parts) {
			t.Errorf("%q:\n got  %s %+v\n want %s %+v", c.text, pattern, *parts, c.pattern, c.parts)
		}
	}
}

func TestNonEARSIsReportedNotDropped(t *testing.T) {
	src := `# Notes

## Requirements

- **REQ-1** The API must reject negative budgets.
- **REQ-2** Make it fast.
- **REQ-3** The API shall queue a job and the worker shall push it.
- Retries should back off.
`
	d := Parse([]byte(src), "notes.md")
	if len(d.Requirements) != 4 {
		t.Fatalf("want all 4 requirements kept, got %d", len(d.Requirements))
	}
	byID := map[string]spec.Issue{}
	for _, is := range d.Issues {
		if is.Line == 0 || is.Fix == "" {
			t.Errorf("issue without a line or fix: %+v", is)
		}
		if _, seen := byID[is.ID]; !seen {
			byID[is.ID] = is
		}
	}
	checks := map[string]string{
		"REQ-1": `"The API shall reject negative budgets."`,
		"REQ-2": "the <system> shall",
		"REQ-3": "split it",
		"REQ-4": `"The Retries shall back off."`,
	}
	for id, fix := range checks {
		if !strings.Contains(byID[id].Fix, fix) {
			t.Errorf("%s: want fix containing %q, got %+v", id, fix, byID[id])
		}
	}
	if d.Requirements[0].Line != 5 || d.Requirements[3].ID != "REQ-4" {
		t.Errorf("lines or generated ids are off: %+v", d.Requirements)
	}
}

// The example spec reads to exactly the worked Spec IR next to it.
func TestExampleMatchesWorkedSpec(t *testing.T) {
	d, err := Format{}.Read([]string{"../../../examples/campaign-sync/spec.md"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../../examples/campaign-sync/ir/spec.json")
	if err != nil {
		t.Fatal(err)
	}
	var want spec.Doc
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	d.Source.Path = want.Source.Path
	if got := canon(d); got != canon(&want) {
		t.Errorf("spec.md and ir/spec.json differ:\n got  %s\n want %s", got, canon(&want))
	}
}

func TestRoundTrip(t *testing.T) {
	for _, path := range []string{"../../../examples/campaign-sync/spec.md", "testdata/mixed.md"} {
		first, err := Format{}.Read([]string{path})
		if err != nil {
			t.Fatal(err)
		}
		out, err := Format{}.Write(first)
		if err != nil {
			t.Fatal(err)
		}
		second := Parse(out, path)
		// Writing gives every requirement an id, so "no id" issues go away.
		kept := first.Issues[:0:0]
		for _, is := range first.Issues {
			if !strings.Contains(is.Message, "has no id") {
				kept = append(kept, is)
			}
		}
		first.Issues = kept
		if canon(first) != canon(second) {
			t.Errorf("%s: round trip changed the document:\n%s\n---\n first  %s\n second %s", path, out, canon(first), canon(second))
		}
	}
}

// canon drops line numbers, which move when a file is rewritten.
func canon(d *spec.Doc) string {
	c := *d
	c.Requirements = append([]spec.Requirement(nil), d.Requirements...)
	for i := range c.Requirements {
		c.Requirements[i].Line = 0
	}
	c.Scenarios = append([]spec.Scenario(nil), d.Scenarios...)
	for i := range c.Scenarios {
		c.Scenarios[i].Line = 0
	}
	c.Issues = append([]spec.Issue(nil), d.Issues...)
	for i := range c.Issues {
		c.Issues[i].Line = 0
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func TestParsedDocsAreValid(t *testing.T) {
	for _, path := range []string{"../../../examples/campaign-sync/spec.md", "testdata/mixed.md"} {
		d, err := Format{}.Read([]string{path})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := core.Validate(b)
		if err != nil || len(errs) > 0 {
			t.Errorf("%s: %v %+v", path, err, errs)
		}
	}
}

package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// A scenario's setup-block steps show under the block's title, closed when
// they pass and open when one fails (HONEY-184 R5).
func TestEvidencePageSetupGroups(t *testing.T) {
	dir := t.TempDir()
	m := plan.Meta{Title: "x", Groups: []plan.Group{
		{Scenario: "SC-1", Block: "campaign", Title: "A live campaign", Steps: []string{"SC-1.campaign.make", "SC-1.campaign.live"}},
		{Scenario: "SC-2", Block: "campaign", Title: "A live campaign", Steps: []string{"SC-2.campaign.make", "SC-2.campaign.live"}},
	}}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, plan.MetaFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	r := &run.Report{Schema: run.Schema, Status: run.Failed, Summary: run.Summary{Passed: 4, Failed: 1, Skipped: 1}, Scenarios: []run.Scenario{
		{ID: "SC-1", Title: "Passes", Status: run.Passed, Steps: []run.Step{
			{ID: "SC-1.campaign.make", Name: "Make it", Status: run.Passed},
			{ID: "SC-1.campaign.live", Name: "Go live", Status: run.Passed},
			{ID: "SC-1.1", Name: "Own step", Status: run.Passed}}},
		{ID: "SC-2", Title: "Setup fails", Status: run.Failed, Steps: []run.Step{
			{ID: "SC-2.campaign.make", Name: "Make it", Status: run.Passed},
			{ID: "SC-2.campaign.live", Name: "Go live", Status: run.Failed, Error: "boom"},
			{ID: "SC-2.1", Name: "Own step", Status: run.Skipped}}},
	}}
	html, err := EvidencePage(r, nil, nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	page := string(html)
	if n := strings.Count(page, `<details class="setup"`); n != 2 {
		t.Fatalf("%d setup groups, want 2", n)
	}
	if !strings.Contains(page, `<details class="setup">`) || !strings.Contains(page, `<details class="setup" open>`) {
		t.Errorf("want one closed group and one open group")
	}
	if !strings.Contains(page, "Setup: A live campaign") || !strings.Contains(page, "1 of 2 setup steps passed") {
		t.Errorf("group summary missing")
	}
	// The scenario's own step sits after the group, not inside it.
	own := strings.Index(page, `id="SC-1.1"`)
	end := strings.Index(page[strings.Index(page, `id="SC-1.campaign.live"`):], "</div></details>")
	if own < 0 || end < 0 || own < strings.Index(page, `id="SC-1.campaign.live"`)+end {
		t.Errorf("own step should come after the setup group closes")
	}
}

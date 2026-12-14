package render

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestEvidenceEnvironment(t *testing.T) {
	r := sqlRun()
	seed := uint64(7)
	r.Environment = []run.Environment{{
		Scenarios: []string{"S-1"}, Stack: "notes", Instance: "notes-1", Source: "plan requires", Started: true, Why: "not running",
		Parts: []run.EnvPart{{Name: "db", Mode: "real", Image: "postgres:16", ImageID: "sha256:0123456789abcdef"},
			{Name: "ads-api", Mode: "mock"}},
		Commit: "abcdef1234567", Data: &run.EnvData{Action: "loaded", Dataset: "small", Seed: &seed, Hash: "sha256:feedfacecafebeef"},
		Healthy: true, Health: json.RawMessage(`{"healthy":true,"dependencies":[{"name":"db","state":"healthy"}]}`),
		Changes: []run.HealthChange{{Part: "db", From: "healthy", To: "down", At: time.Date(2026, 12, 14, 3, 1, 2, 0, time.UTC)}},
	}}
	out, err := EvidencePage(r, nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{
		"Ran against notes · notes-1",
		"<dt>Chosen by</dt><dd>plan requires",
		"loaded small, seed 7",
		"sha256:feedfacecafe",
		"<dt>db</dt><dd>real",
		"postgres:16 sha256:0123456789ab",
		"<dt>ads-api</dt><dd>mock",
		"db went from healthy to down (seen 03:01:02 UTC)",
		"<summary>Full health report</summary>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(page, "not healthy at the start") {
		t.Error("a healthy start is shown as unhealthy")
	}
	r.Environment = nil
	out, _ = EvidencePage(r, nil, nil, "")
	if strings.Contains(string(out), "Ran against") {
		t.Error("a run with no environment shows one")
	}
}

package run

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// R5: secret values and secret-looking names never show.
func TestMasker(t *testing.T) {
	m := NewMasker([]string{"s3cr3t-token", "abc"})
	if got := m.Text(`{"token":"s3cr3t-token","x":1}`); strings.Contains(got, "s3cr3t") {
		t.Errorf("text kept the secret: %s", got)
	}
	if got := m.Header("Authorization", "Bearer anything"); strings.Contains(got, "anything") {
		t.Errorf("header kept the token: %s", got)
	}
	if got := m.Header("Content-Type", "application/json"); got != "application/json" {
		t.Errorf("plain header changed: %s", got)
	}
	if got, masked := m.Value("session_id", "zzz"); !masked || got != Masked {
		t.Errorf("secret-named capture: %q %v", got, masked)
	}
	if got, masked := m.Value("campaign_id", "cmp_1"); masked || got != "cmp_1" {
		t.Errorf("plain capture: %q %v", got, masked)
	}
	if got := m.Text("abc is short"); got != "abc is short" {
		t.Errorf("short values must not be masked: %s", got)
	}
}

// A cut that splits a secret must not leave its start showing.
func TestMaskerCut(t *testing.T) {
	m := NewMasker([]string{"s3cr3t-token"})
	if got := m.Cut("output ends in s3cr3t-to"); strings.Contains(got, "s3cr") || !strings.HasSuffix(got, Masked) {
		t.Errorf("cut kept part of the secret: %q", got)
	}
	if got := m.Cut("a s3cr3t-token b"); got != "a "+Masked+" b" {
		t.Errorf("cut of a whole secret: %q", got)
	}
}

// A secret that is a number is hidden only where it stands alone, so a
// secret 2026 can't cut into a date, a time or a longer number.
func TestNumberSecretsStandAlone(t *testing.T) {
	m := NewMasker([]string{"2026"})
	for in, want := range map[string]string{
		"code 2026":             "code " + Masked,
		"/codes/2026?x=1":       "/codes/" + Masked + "?x=1",
		"20261":                 "20261",
		"v2026":                 "v2026",
		"1.2026":                "1.2026",
		`{"n":2026,"m":"2026"}`: `{"n":` + Masked + `,"m":"` + Masked + `"}`,
	} {
		if got := m.Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
	r := &Report{Schema: Schema, Commit: "abc2026", StartedAt: time.Date(2026, 12, 14, 4, 0, 0, 123000000, time.UTC),
		Plan: PlanRef{Hash: "2026-hash"}, Scenarios: []Scenario{{ID: "S", Steps: []Step{{ID: "S.1", DurationMs: 2026,
			Error: "got 2026", Expects: []ExpectResult{{Actual: json.RawMessage(`2026`)}}}}}}}
	if err := m.Report(r); err != nil {
		t.Fatal(err)
	}
	st := r.Scenarios[0].Steps[0]
	if r.StartedAt.Year() != 2026 || r.Plan.Hash != "2026-hash" || st.DurationMs != 2026 {
		t.Errorf("machine fields changed: %v %q %d", r.StartedAt, r.Plan.Hash, st.DurationMs)
	}
	if st.Error != "got "+Masked || string(st.Expects[0].Actual) != `"`+Masked+`"` {
		t.Errorf("the secret shows: %q %s", st.Error, st.Expects[0].Actual)
	}
}

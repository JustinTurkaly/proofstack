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
	// R5: a password inside a URL never shows, even one no var named.
	got := m.Text(`{"db":"postgres://notes:notes-pw-212@127.0.0.1:5432/notes?sslmode=disable"}`)
	if strings.Contains(got, "notes-pw-212") || !strings.Contains(got, "postgres://notes:"+Masked+"@127.0.0.1:5432/notes") {
		t.Errorf("URL password kept: %s", got)
	}
	// A raw @ in the password, and a URL inside JSON text in a string.
	if got := m.Text(`postgres://notes:p@ss-212@db:5432/notes`); strings.Contains(got, "ss-212") || got != "postgres://notes:"+Masked+"@db:5432/notes" {
		t.Errorf("password with @ kept: %s", got)
	}
	if got := m.Text(`{"out":"{\"db\":\"postgres://notes:pw\\\"q-212@db/notes\"}"}`); strings.Contains(got, "q-212") {
		t.Errorf("password with an escaped quote kept: %s", got)
	}
	if got := m.Text("see http://example.com:8080/a and mailto:x@y.z"); got != "see http://example.com:8080/a and mailto:x@y.z" {
		t.Errorf("URL with no password changed: %s", got)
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

// A number from a database cell is hidden only where no digit stands next
// to it, so a captured 2026 can't cut into a longer number, and the report's
// times and hash are never searched. A secret someone set is hidden as a
// substring even when it is all digits.
func TestNumberSecrets(t *testing.T) {
	m := NewMasker([]string{"83920147"})
	m.AddNumber("2026")
	for in, want := range map[string]string{
		"code 2026":                    "code " + Masked,
		"/codes/2026?x=1":              "/codes/" + Masked + "?x=1",
		"v2026.json":                   "v" + Masked + ".json",
		"20261":                        "20261",
		`{"n":2026,"m":"2026"}`:        `{"n":` + Masked + `,"m":"` + Masked + `"}`,
		"/exports/83920147.json":       "/exports/" + Masked + ".json",
		"acct_83920147 and x839201470": "acct_" + Masked + " and x" + Masked + "0",
	} {
		if got := m.Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
	if got := m.Cut(`{"pin":"8392`); strings.Contains(got, "8392") {
		t.Errorf("Cut kept the start of a secret: %q", got)
	}
	n := NewMasker(nil)
	n.AddNumber("482913")
	if got := n.Cut(`"code 4829`); strings.Contains(got, "4829") {
		t.Errorf("Cut kept the start of a number secret: %q", got)
	}
	if got := n.Cut(`"code 14829`); got != `"code 14829` {
		t.Errorf("Cut masked part of another number: %q", got)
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

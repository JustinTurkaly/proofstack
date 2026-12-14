package run

import (
	"strings"
	"testing"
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

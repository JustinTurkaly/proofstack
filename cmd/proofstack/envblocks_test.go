package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestHealthChanges(t *testing.T) {
	start := json.RawMessage(`{"dependencies":[{"name":"db","state":"healthy"},{"name":"pulsar","state":"healthy"}],
		"surfaces":[{"name":"api","state":"healthy"}]}`)
	end := json.RawMessage(`{"report":{"dependencies":[{"name":"db","state":"healthy"},{"name":"pulsar","state":"down"}],
		"surfaces":[{"name":"api","state":"healthy"},{"name":"ui","state":"healthy"}]}}`)
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	got := healthChanges(start, end, at)
	if len(got) != 2 || got[0].Part != "pulsar" || got[0].From != "healthy" || got[0].To != "down" || !got[0].At.Equal(at) ||
		got[1].Part != "surface ui" || got[1].From != "absent" {
		t.Errorf("changes = %+v", got)
	}
	if got := healthChanges(start, start, at); len(got) != 0 {
		t.Errorf("no change should list nothing, got %+v", got)
	}
	if got := healthChanges(start, json.RawMessage(`{"error":{"message":"lock wait ran out"}}`), at); got != nil {
		t.Errorf("an error document should list nothing, got %+v", got)
	}
	if got := healthChanges(start, json.RawMessage(`oops`), at); got != nil {
		t.Errorf("a bad report should list nothing, got %+v", got)
	}
}

func TestEnvBlocks(t *testing.T) {
	seed := uint64(42)
	var doc ensured
	err := json.Unmarshal([]byte(`{"instance":"notes-1","started":true,"why":"not running","data":"loaded","dataset":"small",
		"report":{"dependencies":[{"name":"db","state":"healthy","url":"postgres://notes:pw-213@127.0.0.1/notes"}]},
		"environment":{"source":"plan requires","parts":[{"name":"db","kind":"dependency","mode":"real","reason":"plan needs sql"}]},
		"record":{"stack":"notes","commit":"abc123","dirty":true,"images":[{"part":"db","image":"postgres:16","id":"sha256:ff"}],"seed":42,"data_hash":"sha256:dd"}}`), &doc)
	if err != nil {
		t.Fatal(err)
	}
	used := []envUsed{{Scenarios: []string{"SC-1"}, Instance: "notes-1", Started: true, doc: &doc,
		end: json.RawMessage(`{"dependencies":[{"name":"db","state":"down"}]}`), endAt: time.Now()},
		{Scenarios: []string{"SC-2"}}} // no environment: left out
	got := envBlocks(used, run.NewMasker(nil))
	if len(got) != 1 {
		t.Fatalf("blocks = %+v", got)
	}
	e := got[0]
	if e.Stack != "notes" || e.Source != "plan requires" || e.Commit != "abc123" || !e.Dirty || !e.Healthy {
		t.Errorf("block = %+v", e)
	}
	if len(e.Parts) != 1 || e.Parts[0].Image != "postgres:16" || e.Parts[0].ImageID != "sha256:ff" || e.Parts[0].Mode != "real" {
		t.Errorf("parts = %+v", e.Parts)
	}
	if e.Data == nil || e.Data.Dataset != "small" || e.Data.Seed == nil || *e.Data.Seed != seed || e.Data.Hash != "sha256:dd" {
		t.Errorf("data = %+v", e.Data)
	}
	if strings.Contains(string(e.Health), "pw-213") {
		t.Errorf("health kept the password: %s", e.Health)
	}
	if len(e.Changes) != 1 || e.Changes[0].Part != "db" || e.Changes[0].To != "down" {
		t.Errorf("changes = %+v", e.Changes)
	}
}

package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeLog(t *testing.T, dir, name string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectCountsEachReplyOnce(t *testing.T) {
	dir := t.TempDir()
	reply := `{"type":"assistant","sessionId":"s1","gitBranch":"b/abc-12-x","timestamp":"2026-01-02T10:00:00Z","message":{"id":"m1","model":"m-large","usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4}}}`
	writeLog(t, dir, "s1.jsonl",
		`{"type":"user","sessionId":"s1","gitBranch":"b/abc-12-x","timestamp":"2026-01-02T09:59:00Z"}`,
		reply, reply,
		`{"type":"assistant","sessionId":"s1","gitBranch":"other","timestamp":"2026-01-02T11:00:00Z","message":{"id":"m2","model":"m-large","usage":{"input_tokens":9}}}`,
		`garbage`)
	r, err := Collect(Options{Logs: dir, Branch: "b/abc-12-x", Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Ticket != "ABC-12" || len(r.Sessions) != 1 || r.Sessions[0].Calls != 1 || r.Seconds != 60 {
		t.Fatalf("got %+v", r)
	}
	if r.Tokens == nil || *r.Tokens != (Tokens{1, 2, 3, 4}) {
		t.Fatalf("tokens %+v", r.Tokens)
	}
}

func TestNoLogsLeavesTokensUnknown(t *testing.T) {
	r, err := Collect(Options{Logs: filepath.Join(t.TempDir(), "none"), Branch: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Tokens != nil || len(r.Unknown) != 2 {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(Markdown(r), "Unknown:** model usage") || strings.Contains(Markdown(r), "Tokens in all") {
		t.Fatalf("markdown:\n%s", Markdown(r))
	}
}

func TestTotalsKeepsTheNewestRecordPerBranch(t *testing.T) {
	s := Session{ID: "a", Started: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC), Seconds: 10, Calls: 1, Measured: true,
		Models: []ModelUse{{Model: "m", Calls: 1, Tokens: Tokens{Input: 5}}}}
	old := &Record{Schema: Schema, Branch: "b", CollectedAt: time.Unix(1, 0), Sessions: []Session{s}}
	s2 := s
	s2.ID = "b"
	newer := &Record{Schema: Schema, Branch: "b", CollectedAt: time.Unix(2, 0), Sessions: []Session{s, s2}, CI: &CI{Minutes: 3, Cost: 0.5}}
	rep, err := Totals([]*Record{old, newer}, ByPR, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Groups) != 1 || rep.Groups[0].Sessions != 2 || *rep.Groups[0].CIMinutes != 3 || rep.Groups[0].Tokens.Input != 10 {
		t.Fatalf("got %+v", rep.Groups)
	}
	if _, err := Totals(nil, "week", nil); err == nil {
		t.Fatal("want an error for an unknown grouping")
	}
}

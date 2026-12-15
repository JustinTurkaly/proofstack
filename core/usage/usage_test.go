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

func line(sess, branch, at, msg string) string {
	s := `{"type":"assistant","sessionId":"` + sess + `","gitBranch":"` + branch + `","cwd":"/r","timestamp":"` + at + `"`
	if msg != "" {
		s += `,"message":{"id":"` + msg + `","model":"m","usage":{"input_tokens":100,"output_tokens":10}}`
	}
	return s + "}"
}

func TestResumedSessionCountsCopiedMessagesOnce(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "s1.jsonl", line("s1", "feat/x-1", "2026-01-02T09:00:00Z", "a"))
	writeLog(t, dir, "s2.jsonl", line("s2", "feat/x-1", "2026-01-02T09:00:00Z", "a"), line("s2", "feat/x-1", "2026-01-02T09:05:00Z", "b"))
	r, err := Collect(Options{Logs: dir, Branch: "feat/x-1"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Tokens == nil || r.Tokens.Total() != 220 || len(r.Models) != 1 || r.Models[0].Calls != 2 {
		t.Fatalf("want 2 calls, 220 tokens; got %+v %+v", r.Models, r.Tokens)
	}
}

func TestSessionTimeCountsOnlyThisBranch(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "s.jsonl",
		line("s", "feat/x-1", "2026-01-02T09:00:00Z", ""),
		line("s", "feat/x-1", "2026-01-02T09:10:00Z", ""),
		line("s", "feat/y-2", "2026-01-02T12:00:00Z", ""),
		line("s", "feat/y-2", "2026-01-02T17:00:00Z", ""),
		line("s", "feat/x-1", "2026-01-02T17:05:00Z", ""),
		line("s", "feat/x-1", "2026-01-02T17:10:00Z", ""))
	x, _ := Collect(Options{Logs: dir, Branch: "feat/x-1"})
	y, _ := Collect(Options{Logs: dir, Branch: "feat/y-2"})
	if x.Seconds != 15*60 || y.Seconds != 5*3600 {
		t.Fatalf("want 15m and 5h, got %ds and %ds", x.Seconds, y.Seconds)
	}
	other, _ := Collect(Options{Logs: dir, Branch: "feat/x-1", Cwd: []string{"/elsewhere"}})
	if len(other.Sessions) != 0 {
		t.Fatalf("cwd filter kept %+v", other.Sessions)
	}
}

func TestReportMarksPartialTotals(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "s.jsonl", line("s", "feat/x-1", "2026-01-02T09:00:00Z", "a"),
		`{"type":"assistant","sessionId":"s","gitBranch":"feat/x-1","timestamp":"2026-01-02T09:01:00Z","message":{"id":"c","model":"m"}}`)
	r, _ := Collect(Options{Logs: dir, Branch: "feat/x-1"})
	rep, err := Totals([]*Record{r}, ByTicket, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := rep.Total
	if !g.TokensPartial || !g.CIPartial || len(g.Unknown) != 2 {
		t.Fatalf("got %+v", g)
	}
}

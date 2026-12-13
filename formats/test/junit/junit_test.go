package junit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/run"
)

const report = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="api tests" time="3.5">
  <testsuite name="campaigns" time="2.25" timestamp="2026-12-13T10:00:00">
    <testcase classname="campaigns" name="creates a sync job" time="0.5"/>
    <testcase classname="campaigns" name="rejects a negative budget" time="1,250.5">
      <failure message="expected 422, got 200" type="AssertionError">at test_campaigns.py:42</failure>
    </testcase>
    <testcase classname="partners.Retry" name="retries on 429" time="0.1">
      <error message="connection refused"/>
    </testcase>
    <testcase classname="campaigns" name="pauses a campaign">
      <skipped message="not built yet"/>
    </testcase>
  </testsuite>
  <testsuite name="outer">
    <testsuite name="inner">
      <testcase name="nested case" time="0.01"/>
    </testsuite>
  </testsuite>
  <testsuite name="empty"/>
</testsuites>`

// R4: a JUnit report becomes Run IR with pass, fail and time per test.
func TestRead(t *testing.T) {
	r, err := Read(strings.NewReader(report), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if errs := run.Check(r); len(errs) > 0 {
		t.Fatalf("not valid Run IR: %v", errs)
	}
	if r.Format != "junit" || r.Commit != "abc" || r.Plan.Title != "api tests" || r.StartedAt.IsZero() {
		t.Errorf("header: %+v", r)
	}
	if r.Status != run.Failed || r.Summary != (run.Summary{Passed: 2, Failed: 1, Skipped: 1, Errored: 1}) {
		t.Errorf("status %s, summary %+v", r.Status, r.Summary)
	}
	if len(r.Scenarios) != 2 || r.Scenarios[1].Title != "inner" {
		t.Fatalf("scenarios: %+v", r.Scenarios)
	}
	sc := r.Scenarios[0]
	if sc.ID != "S1" || sc.DurationMs != 2250 || sc.Status != run.Errored {
		t.Errorf("scenario: %+v", sc)
	}
	want := []struct {
		id, name, status, err string
		ms                    int64
	}{
		{"S1.1", "creates a sync job", run.Passed, "", 500},
		{"S1.2", "rejects a negative budget", run.Failed, "expected 422, got 200\nat test_campaigns.py:42", 1250500},
		{"S1.3", "partners.Retry: retries on 429", run.Errored, "connection refused", 100},
		{"S1.4", "pauses a campaign", run.Skipped, "not built yet", 0},
	}
	for i, w := range want {
		s := sc.Steps[i]
		if s.ID != w.id || s.Name != w.name || s.Status != w.status || s.Error != w.err || s.DurationMs != w.ms {
			t.Errorf("step %d: %+v, want %+v", i, s, w)
		}
	}
	if r.Scenarios[1].DurationMs != 10 {
		t.Errorf("a suite with no time takes its cases' total: %d", r.Scenarios[1].DurationMs)
	}
}

func TestReadOneSuite(t *testing.T) {
	r, err := Read(strings.NewReader(`<testsuite name="solo"><testcase name="a" time="0.2"/></testsuite>`), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Scenarios) != 1 || r.Scenarios[0].Title != "solo" || r.Status != run.Passed || r.DurationMs != 200 {
		t.Errorf("%+v", r)
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "results.xml")
	os.WriteFile(path, []byte(`<testsuite><testcase name="a"/></testsuite>`), 0o644)
	r, err := ReadFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Plan.Title != "results" || r.Scenarios[0].Title != "Suite 1" {
		t.Errorf("titles: %q %q", r.Plan.Title, r.Scenarios[0].Title)
	}
	os.WriteFile(path, []byte(`<html><body/></html>`), 0o644)
	if _, err := ReadFile(path, ""); !errors.Is(err, ErrNotJUnit) {
		t.Errorf("want ErrNotJUnit, got %v", err)
	}
	os.WriteFile(path, []byte(`<testsuite><testcase`), 0o644)
	if _, err := ReadFile(path, ""); err == nil {
		t.Error("broken XML should fail")
	}
}

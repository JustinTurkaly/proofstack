package findings

import (
	"encoding/json"
	"strings"
	"testing"
)

func ptr(n int) *int { return &n }

func TestRunKeepsMergesAndDrops(t *testing.T) {
	f := &File{Schema: Schema, Findings: []Finding{
		{ID: "A", Reviewer: "r1", Title: "adds", RootCause: "Adds the discount", Command: "echo total: 110", Want: &Want{OutputContains: []string{"total: 90"}}},
		{ID: "B", Reviewer: "r2", Title: "adds again", RootCause: "adds  the discount", Command: "echo total: 100; exit 3", Want: &Want{ExitCode: ptr(0)}},
		{ID: "C", Reviewer: "r2", Title: "naming"},
		{ID: "D", Title: "fine", Command: "echo ok", Want: &Want{OutputContains: []string{"ok"}, OutputLacks: []string{"panic"}}},
		{ID: "E", Title: "no root cause", Command: "echo panic", Want: &Want{OutputLacks: []string{"panic"}}},
	}}
	if errs := Check(f); len(errs) > 0 {
		t.Fatalf("check: %v", errs)
	}
	r := Run(f, Options{Dir: "."})
	if !r.Blocking || r.Summary != (Summary{Findings: 5, Kept: 2, Merged: 1, Dropped: 2}) {
		t.Fatalf("summary %+v blocking %v", r.Summary, r.Blocking)
	}
	k := r.Kept[0]
	if strings.Join(k.IDs, ",") != "A,B" || strings.Join(k.Reviewers, ",") != "r1,r2" || len(k.Repros) != 2 {
		t.Errorf("merged: %+v", k)
	}
	if got := k.Repros[1].Broken; len(got) != 1 || got[0] != "exit code 3, want 0" {
		t.Errorf("broken: %v", got)
	}
	if r.Kept[1].ID != "E" || r.Kept[1].Repros[0].Broken[0] != `output has "panic"` {
		t.Errorf("E: %+v", r.Kept[1])
	}
	if r.Dropped[0].ID != "C" || !strings.Contains(r.Dropped[0].Reason, "no command") ||
		r.Dropped[1].ID != "D" || !strings.Contains(r.Dropped[1].Reason, "didn't reproduce") {
		t.Errorf("dropped: %+v", r.Dropped)
	}
	md := Markdown(r)
	for _, want := range []string{Marker, "2 findings reproduce", "#### A, B adds", "Found by r1 and r2.", "$ echo total: 110", "<details><summary>2 findings left out"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestRunNothingKept(t *testing.T) {
	f := &File{Schema: Schema, Findings: []Finding{{ID: "A", Title: "fine", Command: "echo ok", Want: &Want{OutputContains: []string{"ok"}}}}}
	r := Run(f, Options{Dir: "."})
	if r.Blocking || len(r.Dropped) != 1 {
		t.Fatalf("%+v", r)
	}
	if md := Markdown(r); !strings.Contains(md, "No finding reproduced") {
		t.Errorf("markdown: %s", md)
	}
}

func TestRunKeepsAHang(t *testing.T) {
	f := &File{Schema: Schema, Findings: []Finding{{ID: "A", Title: "hangs", Command: "sleep 5", Want: &Want{ExitCode: ptr(0)}}}}
	r := Run(f, Options{Dir: ".", Timeout: 200e6})
	if !r.Blocking || len(r.Kept) != 1 || !strings.Contains(r.Kept[0].Repros[0].Broken[0], "didn't finish") {
		t.Fatalf("%+v", r)
	}
}

func TestMarkdownFencesAndMergedGap(t *testing.T) {
	step := json.RawMessage(`{"id":"SC-2.1","kind":"cli","name":"Run it","cli":{"command":"sh"}}`)
	f := &File{Schema: Schema, Findings: []Finding{
		{ID: "A", Title: "breaks out", Kind: KindBug, RootCause: "rc", Command: "echo '```'; echo pwned; false", Want: &Want{ExitCode: ptr(0)}},
		{ID: "B", Title: "gap", Kind: KindMissingRequirement, RootCause: "RC", Command: "false", Want: &Want{ExitCode: ptr(0)},
			EARS: "When the user runs it, the tool shall print ok.", PlanStep: step},
	}}
	md := Markdown(Run(f, Options{Dir: "."}))
	if !strings.Contains(md, "````sh\n$ echo '```'; echo pwned; false\n```\npwned\n````\n") {
		t.Errorf("backticks in the command broke the fence:\n%s", md)
	}
	if !strings.Contains(md, "Proposed requirement:") || !strings.Contains(md, `"id": "SC-2.1"`) {
		t.Errorf("merged gap lost its proposal:\n%s", md)
	}
}

func TestCheck(t *testing.T) {
	step := json.RawMessage(`{"id":"SC-2.1","kind":"cli","name":"Run it","cli":{"command":"sh"}}`)
	f := &File{Schema: "nope", Findings: []Finding{
		{ID: "A", Title: "x", Command: "true"},
		{ID: "A", Title: "", Kind: "odd"},
		{ID: "B", Title: "gap", Kind: KindMissingRequirement, EARS: "Discounts should work."},
		{ID: "C", Title: "gap", Kind: KindMissingRequirement, EARS: "When given a discount, the tool shall subtract it.", PlanStep: json.RawMessage(`{"id":"SC-2.1","kind":"cli","name":"x"}`)},
		{ID: "D", Title: "gap", Kind: KindMissingRequirement, EARS: "When given a discount, the tool shall subtract it.", PlanStep: step},
	}}
	var got []string
	for _, e := range Check(f) {
		got = append(got, e.Path)
	}
	want := "$.schema $.findings[0].want $.findings[1].id $.findings[1].title $.findings[1].kind $.findings[2].ears $.findings[2].plan_step $.findings[3].plan_step"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}
}

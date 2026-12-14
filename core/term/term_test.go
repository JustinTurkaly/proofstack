package term

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestPlainWhenNotATerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	var b bytes.Buffer
	s := For(&b)
	if s.On() {
		t.Fatal("a buffer isn't a terminal")
	}
	if got := s.Green("ok") + s.Mark("passed") + s.State("failed"); got != "okfailed" {
		t.Fatalf("plain style changed text: %q", got)
	}
	s.Error(&b, "proofstack", "no command given", "run proofstack help")
	if want := "proofstack: no command given\n  fix: run proofstack help\n"; b.String() != want {
		t.Fatalf("plain error = %q, want %q", b.String(), want)
	}
}

func TestNoColorBeatsForceColor(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("NO_COLOR", "1")
	if Enabled(&bytes.Buffer{}) {
		t.Fatal("NO_COLOR must turn color off")
	}
	t.Setenv("NO_COLOR", "")
	if !Enabled(&bytes.Buffer{}) {
		t.Fatal("FORCE_COLOR must turn color on")
	}
}

func TestLivePlainPrintsOneLineEach(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var b bytes.Buffer
	l := NewLive(&b, "envstack: ", true)
	l.Wait("starting redis with Compose")
	l.Done("dependencies ready in 1s")
	l.Note("stopped hello (pid 7)")
	l.Warn("port 8080 is taken")
	l.Stop(true)
	want := "envstack: starting redis with Compose\nenvstack: dependencies ready in 1s\nenvstack: stopped hello (pid 7)\nenvstack: warning: port 8080 is taken\n"
	if b.String() != want {
		t.Fatalf("got %q, want %q", b.String(), want)
	}
}

func TestLiveSpinsAndEndsWithAMark(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("PROOFSTACK_SPINNER", "1")
	var b bytes.Buffer
	l := NewLive(&b, "envstack: ", true)
	l.Wait("waiting for /healthz")
	time.Sleep(200 * time.Millisecond)
	l.Stop(false)
	l.Stop(false) // a second stop is a no-op
	out := b.String()
	for _, want := range []string{"waiting for /healthz", "✗", "\r\x1b[2K"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q lacks %q", out, want)
		}
	}
	if strings.Count(out, "✗") != 1 {
		t.Fatalf("want one end mark, got %q", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatal("the last line must end")
	}
}

func TestStateWordsWithUnderscores(t *testing.T) {
	s := Style{on: true}
	if got := s.Mark("not_started"); !strings.Contains(got, "○") {
		t.Fatalf("Mark(not_started) = %q", got)
	}
	if got := s.State("not_checked"); got == "not_checked" {
		t.Fatalf("State(not_checked) was not colored")
	}
}

// FORCE_COLOR in a CI log colors the lines but never animates them.
func TestLiveForcedColorWithoutATerminalDoesNotMove(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("PROOFSTACK_SPINNER", "")
	var b bytes.Buffer
	l := NewLive(&b, "envstack: ", true)
	l.Wait("waiting for /healthz")
	time.Sleep(100 * time.Millisecond)
	l.Stop(false)
	l.Stop(false)
	out := b.String()
	if strings.Contains(out, "\r") || strings.Count(out, "\n") != 2 || strings.Count(out, "✗") != 1 {
		t.Fatalf("want two still lines ending in one cross, got %q", out)
	}
}

// A warning while the spinner runs goes above it, and the spinner keeps
// going to end with its own mark.
func TestLiveWarnKeepsTheSpinnerGoing(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("PROOFSTACK_SPINNER", "1")
	var b bytes.Buffer
	l := NewLive(&b, "", true)
	l.Wait("starting redis")
	l.Warn("port 8080 is taken")
	l.Stop(false)
	out := b.String()
	if strings.Contains(out, "✓") || strings.Count(out, "✗") != 1 || !strings.Contains(out, "port 8080 is taken") {
		t.Fatalf("got %q", out)
	}
}

func TestClipKeepsOneRow(t *testing.T) {
	if got := clip("abcdef", 4); got != "abc…" {
		t.Fatalf("clip = %q", got)
	}
	if got := clip("abc", 4); got != "abc" {
		t.Fatalf("clip = %q", got)
	}
}

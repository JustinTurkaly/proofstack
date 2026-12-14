package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWrap(t *testing.T) {
	cases := []string{
		"short",
		"ab " + strings.Repeat("x", 200),
		strings.Repeat("word ", 60),
		strings.Repeat("é", 250),
	}
	for _, s := range cases {
		got := wrap(s, 40)
		for _, l := range got {
			if n := utf8.RuneCountInString(l); n > 40 {
				t.Errorf("line of %d runes: %q", n, l)
			}
			if !utf8.ValidString(l) {
				t.Errorf("split a character: %q", l)
			}
		}
		joined := strings.ReplaceAll(strings.Join(got, " "), " ", "")
		if joined != strings.ReplaceAll(s, " ", "") {
			t.Errorf("wrap lost text of %q", s[:10])
		}
	}
}

func TestWholeHoldsBackSplitText(t *testing.T) {
	b := []byte("ok \xe2\x9c") // half of a check mark
	if got := whole(b); got != 3 {
		t.Fatalf("whole = %d, want 3", got)
	}
	if got := whole([]byte("ab\x1b[38;5")); got != 2 {
		t.Fatalf("whole = %d, want 2 (an open escape)", got)
	}
	if got := whole([]byte("ab\x1b[0m")); got != 6 {
		t.Fatalf("whole = %d, want 6", got)
	}
}

func TestWriteDrawsSpinnerRedraws(t *testing.T) {
	r := &recorder{pen: soft}
	r.write("\r\x1b[2K\x1b[38;5;111m⠋\x1b[0m starting")
	r.write("\r\x1b[2K\x1b[38;5;78m✓\x1b[0m started\n")
	s := r.shown()
	if len(s) != 1 {
		t.Fatalf("want one row, got %d", len(s))
	}
	var got []rune
	for _, c := range s[0].cells {
		got = append(got, c.r)
	}
	if string(got) != "✓ started" || s[0].cells[0].c != green {
		t.Fatalf("row = %q", string(got))
	}
}

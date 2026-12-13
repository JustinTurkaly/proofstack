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

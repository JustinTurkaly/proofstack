package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The release notes name the schema versions this build speaks, so the
// envstack list in .goreleaser.yaml must match the code.
func TestReleaseNotesNameTheSchemas(t *testing.T) {
	b, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, header, ok := strings.Cut(string(b), "header: |")
	if !ok {
		t.Fatal(".goreleaser.yaml has no release header")
	}
	var inNotes, inCode []string
	for _, m := range regexp.MustCompile("`(envstack\\.[a-z]+/v[0-9]+)`").FindAllStringSubmatch(header, -1) {
		inNotes = append(inNotes, m[1])
	}
	for _, s := range schemas {
		inCode = append(inCode, s)
	}
	sort.Strings(inNotes)
	sort.Strings(inCode)
	if strings.Join(inNotes, " ") != strings.Join(inCode, " ") {
		t.Fatalf("release notes list %v, the code speaks %v", inNotes, inCode)
	}
}

// The release builds envstack for macOS and Linux only.
func TestReleaseBuildsEnvstack(t *testing.T) {
	b, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"main: ./cmd/envstack", "goos: [linux, darwin]", `name_template: "envstack_{{ .Version }}_{{ .Os }}_{{ .Arch }}"`} {
		if !strings.Contains(s, want) {
			t.Errorf(".goreleaser.yaml lacks %q", want)
		}
	}
}

package features

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const full = `# Sign-in

## Sub-features
- Password sign-in

## How to get to it (user point of view)
Open the app and press Sign in.

## Driving it
POST /login

## Gotchas
None yet.

## Covered by
- Requirements: REQ-1, ` + "`REQ-2`" + `
- Plans: tests/e2e/sign-in
`

func TestRead(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "README.md", "# Features\n\n- [Sign-in](sign-in.md)\n- [Gone](gone.md)\n")
	write(t, dir, "sign-in.md", full)
	write(t, dir, "stray.md", "Not a feature\n\n## Gotchas\n")
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Features) != 2 || m.Features[0].Title != "Sign-in" || m.Features[1].File != "stray.md" {
		t.Fatalf("features = %+v", m.Features)
	}
	f := m.Features[0]
	if strings.Join(f.Requirements, " ") != "REQ-1 REQ-2" || strings.Join(f.Plans, " ") != "tests/e2e/sign-in" {
		t.Errorf("covered by = %v %v", f.Requirements, f.Plans)
	}
	var got []string
	for _, i := range m.Issues {
		got = append(got, i.String())
	}
	want := []string{
		"README.md:4: links gone.md, which isn't in the folder",
		"stray.md: isn't listed in README.md",
		`stray.md:1: has no "# Title" line`,
		`stray.md: has no "## Sub-features" section`,
		`stray.md: has no "## How to get to it" section`,
		`stray.md: has no "## Driving it" section`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("issues:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestReadNoReadme(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", full)
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Issues) != 2 || !strings.Contains(m.Issues[0].Message, "no README.md") {
		t.Errorf("issues = %v", m.Issues)
	}
}

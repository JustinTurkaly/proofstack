package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	code, out, _ := call("--json", "version")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var d versionDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if d.Version == "" || d.Schemas["spec"] != "proofstack.spec/v1" || d.Schemas["plan"] != "proofstack.plan/v1" || d.Schemas["run"] != "proofstack.run/v1" {
		t.Fatalf("version: %+v", d)
	}
	defer func(v, c string) { version, commit = v, c }(version, commit)
	version, commit = "1.2.3", "abc1234"
	if _, out, _ := call("--version"); !strings.HasPrefix(out, "proofstack 1.2.3 (abc1234)\nschemas: proofstack.spec/v1") {
		t.Fatalf("plain version:\n%s", out)
	}
}

// The release notes name the schema versions this build speaks, so the
// list in .goreleaser.yaml must match the code.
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
	for _, m := range regexp.MustCompile("`(proofstack\\.[a-z]+/v[0-9]+)`").FindAllStringSubmatch(header, -1) {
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

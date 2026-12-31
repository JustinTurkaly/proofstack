package curl

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

func sourceFolder(t *testing.T, p *plan.Plan) string {
	t.Helper()
	files, gaps := Emit(p)
	if len(gaps) > 0 {
		t.Fatal(gaps)
	}
	src, err := SourceOnly(p, files)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir, src)
	return dir
}

func TestSourceOnlyReadsAsItsScripts(t *testing.T) {
	for name, p := range map[string]*plan.Plan{"example": loadIR(t), "rich": richPlan()} {
		saved := t.TempDir()
		files, _ := Emit(p)
		write(t, saved, files)
		want, err := ReadPlan(saved)
		if err != nil {
			t.Fatal(err)
		}
		dir := sourceFolder(t, p)
		got, made, err := readFolder(dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) || plan.Hash(got) != plan.Hash(want) {
			t.Errorf("%s: the plan read from its source differs from the one read from its scripts", name)
		}
		for _, f := range made {
			if b, err := os.ReadFile(filepath.Join(saved, f.Name)); err != nil || !bytes.Equal(b, f.Data) {
				t.Errorf("%s: %s isn't the script emit saves (%v)", name, f.Name, err)
			}
		}
		if len(made) != len(files)-1 { // all but proofstack.json
			t.Errorf("%s: made %d files, emit saves %d", name, len(made), len(files))
		}
		if m, _ := filepath.Glob(filepath.Join(dir, "*.sh")); len(m) > 0 {
			t.Errorf("%s: scripts were left in the folder: %v", name, m)
		}
	}
}

func TestSourceOnlyRefusesWhatItCannotRun(t *testing.T) {
	edit := func(from, to string) string {
		dir := sourceFolder(t, loadIR(t))
		path := filepath.Join(dir, SourceFile)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), from) {
			t.Fatalf("the source has no %s", from)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	for name, dir := range map[string]string{
		"not JSON":         edit("{", ""),
		"an unknown field": edit(`"title"`, `"titel"`),
		"variables":        edit(`"scenarios"`, `"vars":[{"name":"x","value":"1"}],"scenarios"`),
		"a setup block": edit(`"scenarios": [
    {"id"`, `"blocks":[{"name":"b","steps":[{"id":"B-1","kind":"cli","name":"Fail","cli":{"command":"false"}}]}],"scenarios":[{"setup":[{"block":"b"}],"id"`),
		"a step curl can't write": edit(`"path":"$.`, `"path":"$..`),
	} {
		if _, err := ReadPlan(dir); !errors.Is(err, ErrBadSource) || !strings.Contains(err.Error(), SourceFile) {
			t.Errorf("%s: %v", name, err)
		}
	}
	both := sourceFolder(t, loadIR(t))
	files, _ := Emit(loadIR(t))
	write(t, both, files)
	if _, err := ReadPlan(both); !errors.Is(err, ErrBoth) {
		t.Errorf("source and scripts together: %v", err)
	}
}

package plugin_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
)

const goodCaps = `echo '{"protocol":1,"caps":{"kinds":["http"]}}'`

// fake puts a shell-script plugin on a fresh PATH. body runs for every
// subcommand but caps, which answers goodCaps.
func fake(t *testing.T, name, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = caps ]; then " + goodCaps + "; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, plugin.Prefix+name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func find(t *testing.T, name string) *plugin.Plugin {
	t.Helper()
	p, err := plugin.Find(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// R3: a failing plugin is reported by name, subcommand and stderr.
func TestFailureNamesPluginCommandAndStderr(t *testing.T) {
	fake(t, "sad", `echo "the parser fell over" >&2; exit 2`)
	_, err := find(t, "sad").Read(t.TempDir())
	var pe *plugin.Error
	if !errors.As(err, &pe) {
		t.Fatalf("got %v, want a plugin.Error", err)
	}
	if pe.Plugin != "sad" || pe.Command != "parse" || !strings.Contains(pe.Stderr, "the parser fell over") {
		t.Errorf("error is %+v", pe)
	}
	if !strings.Contains(err.Error(), "proofstack-sad parse") {
		t.Errorf("message %q doesn't name the plugin and subcommand", err)
	}
}

// R3: invalid JSON is a failure too.
func TestInvalidJSON(t *testing.T) {
	fake(t, "garbled", `echo '{"schema": '`)
	_, err := find(t, "garbled").Read(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("got %v, want an invalid JSON error", err)
	}
}

func TestExit3IsAMissingTool(t *testing.T) {
	fake(t, "needy", `echo "needs node" >&2; exit 3`)
	_, err := find(t, "needy").Run(context.Background(), t.TempDir(), nil)
	if !errors.Is(err, backend.ErrToolMissing) || !strings.Contains(err.Error(), "needs node") {
		t.Fatalf("got %v, want a missing tool error with the stderr", err)
	}
}

// A file name that would leave the folder becomes a gap, not a file.
func TestEmitRefusesPaths(t *testing.T) {
	fake(t, "sneaky", `cat >/dev/null; echo '{"files":[{"name":"../x","content":"hi"}],"gaps":[]}'`)
	files, gaps := find(t, "sneaky").Emit(&plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1"}}})
	if len(files) != 0 || len(gaps) != 1 || gaps[0].Scenario != "SC-1" || !strings.Contains(gaps[0].Message, "../x") {
		t.Fatalf("files %v, gaps %v", files, gaps)
	}
}

func TestProtocolMismatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "proofstack-old"), []byte("#!/bin/sh\necho '{\"protocol\":0,\"caps\":{}}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, err := plugin.Find(context.Background(), "old"); err == nil || !strings.Contains(err.Error(), "protocol 0") {
		t.Fatalf("got %v, want a protocol error", err)
	}
}

func TestListAndNotFound(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		for _, name := range []string{"proofstack-one", "proofstack-Bad_Name", "other"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("PATH", first+string(os.PathListSeparator)+second)
	got := plugin.List()
	if len(got) != 1 || got[0].Name != "one" || filepath.Dir(got[0].Path) != first {
		t.Errorf("List gave %+v, want only one, from the first folder", got)
	}
	if _, err := plugin.Find(context.Background(), "missing"); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
	if _, err := plugin.Find(context.Background(), "../one"); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("a name with a path got %v, want ErrNotFound", err)
	}
}

func TestTrailingDataAndReservedName(t *testing.T) {
	fake(t, "trailing", `echo '{"schema":"proofstack.plan/v1"}}'`)
	if _, err := find(t, "trailing").Read(t.TempDir()); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Errorf("got %v, want trailing data refused", err)
	}
	fake(t, "marker", `cat >/dev/null; echo '{"files":[{"name":"`+plugin.FormatFile+`","content":"hurl"}],"gaps":[]}'`)
	if _, _, err := find(t, "marker").EmitPlan(&plan.Plan{}); err == nil {
		t.Error("a plugin wrote the format file")
	}
}

// A failing emit is an error from EmitPlan, so a missing tool keeps exit 3.
func TestEmitPlanKeepsTheError(t *testing.T) {
	fake(t, "needy", `echo "needs node" >&2; exit 3`)
	if _, _, err := find(t, "needy").EmitPlan(&plan.Plan{}); !errors.Is(err, backend.ErrToolMissing) {
		t.Errorf("got %v, want a missing tool error", err)
	}
}

func TestListSkipsRelativePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "proofstack-here"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	t.Setenv("PATH", ".")
	if got := plugin.List(); len(got) != 0 {
		t.Errorf("List ran a plugin from a relative PATH entry: %+v", got)
	}
}

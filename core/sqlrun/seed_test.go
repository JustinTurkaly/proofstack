package sqlrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// fakeEnvstack writes a script that answers like envstack data make: one
// record, two records, or an error, by the factory name it gets.
func fakeEnvstack(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "envstack")
	script := `#!/bin/sh
echo "$@" >> "$0.log"
case "$4" in
db.app.drafts*) case "$*" in
  *--count*) echo '{"records":[{"id":1,"name":"a","api_token":"tok-1"},{"id":2,"name":"b","api_token":"tok-2"}]}' ;;
  *) echo '{"record":{"id":7,"name":"Spring sale","tags":["x"],"note":null}}' ;;
  esac ;;
demo) echo '{"instance":"main","dataset":"demo"}' ;;
*) echo '{"error":{"code":"unknown_factory","message":"no factory named nope","fix":"envstack data list shows the factories"}}'; exit 2 ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func seedStep(id string, sd plan.Seed) plan.Step {
	return plan.Step{ID: id, Name: "seed", Kind: plan.KindSeed, Seed: &sd}
}

func TestSeedArgs(t *testing.T) {
	args, err := SeedArgs(&plan.Seed{Factory: "db.app.drafts:active", Count: 2, As: "d",
		Set: []plan.Pair{{Name: "name", Value: "for {{who}}"}}}, map[string]string{"who": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(args, " "); got != "data make db.app.drafts:active --count 2 --set name=for ada" {
		t.Errorf("args %q", got)
	}
	if _, err := SeedArgs(&plan.Seed{Factory: "f", Set: []plan.Pair{{Name: "n", Value: "{{gone}}"}}}, nil); err == nil || !strings.Contains(err.Error(), "{{gone}}") {
		t.Errorf("a missing var: %v", err)
	}
	if args, _ := SeedArgs(&plan.Seed{Dataset: "demo"}, nil); strings.Join(args, " ") != "data load demo" {
		t.Errorf("dataset args %v", args)
	}
	if p := SeedPrefix(&plan.Seed{Factory: "db.app.drafts:active"}); p != "db_app_drafts" {
		t.Errorf("prefix %q", p)
	}
}

func TestSeed(t *testing.T) {
	bin := fakeEnvstack(t)
	ctx := context.Background()

	out, got := Seed(ctx, bin, seedStep("S.1", plan.Seed{Factory: "db.app.drafts", As: "draft"}), nil, run.NewMasker(nil))
	if out.Status != run.Passed || got["draft_id"] != "7" || got["draft_name"] != "Spring sale" ||
		got["draft_tags"] != `["x"]` || got["draft_note"] != "" || got["draft_count"] != "1" {
		t.Errorf("one record: %+v %v", out, got)
	}

	mask := run.NewMasker(nil)
	out, got = Seed(ctx, bin, seedStep("S.2", plan.Seed{Factory: "db.app.drafts", Count: 2}), nil, mask)
	if got["db_app_drafts_2_id"] != "2" || got["db_app_drafts_id"] != "1" || got["db_app_drafts_count"] != "2" {
		t.Errorf("two records: %v", got)
	}
	for _, c := range out.Captures {
		if strings.Contains(c.Name, "api_token") && !c.Masked {
			t.Errorf("secret field %s not masked", c.Name)
		}
	}
	if strings.Contains(mask.Text("tok-1"), "tok-1") {
		t.Error("the masker doesn't hide a seeded secret afterwards")
	}

	out, got = Seed(ctx, bin, seedStep("S.3", plan.Seed{Factory: "nope"}), nil, run.NewMasker(nil))
	if out.Status != run.Failed || got != nil || !strings.Contains(out.Error, "envstack data make nope: no factory named nope") ||
		!strings.Contains(out.Error, "fix: envstack data list") || out.Response == nil || *out.Response.ExitCode != 2 {
		t.Errorf("failed seed: %+v", out)
	}

	out, got = Seed(ctx, bin, seedStep("S.4", plan.Seed{Dataset: "demo"}), nil, run.NewMasker(nil))
	if out.Status != run.Passed || len(got) != 0 {
		t.Errorf("dataset: %+v %v", out, got)
	}
}

func TestInterleaveSeed(t *testing.T) {
	bin := fakeEnvstack(t)
	http := plan.Step{ID: "A.2", Name: "use", Kind: plan.KindHTTP, Request: &plan.Request{Method: "GET", URL: "/{{draft_id}}"}}
	p := &plan.Plan{Schema: plan.Schema, Title: "t", Scenarios: []plan.Scenario{
		{ID: "A", Title: "seeded", Steps: []plan.Step{seedStep("A.1", plan.Seed{Factory: "db.app.drafts", As: "draft"}), http}},
	}}
	f := &fakeFormat{}
	r, code, _, err := Interleave(context.Background(), Folder{Dir: t.TempDir(), Plan: p, Format: "fake", Emit: f.emit, Run: f.run, Envstack: bin})
	if err != nil || code != 0 {
		t.Fatal(err, code)
	}
	if len(f.seen) != 1 || f.seen[0]["draft_id"] != "7" {
		t.Errorf("the step after the seed got %v", f.seen)
	}
	if s := r.Scenarios[0]; s.Status != run.Passed || len(s.Steps) != 2 {
		t.Errorf("scenario: %+v", s)
	}

	t.Setenv("PATH", t.TempDir())
	_, _, _, err = Interleave(context.Background(), Folder{Dir: t.TempDir(), Plan: p, Format: "fake", Emit: f.emit, Run: f.run})
	if !errors.Is(err, ErrNoEnvstack) {
		t.Errorf("no envstack on PATH: %v", err)
	}
}

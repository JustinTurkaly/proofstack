package conformance_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/conformance"
	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
)

func TestBuiltIns(t *testing.T) {
	for _, b := range []backend.Backend{hurl.Backend{}, curl.Backend{}} {
		t.Run(b.Name(), func(t *testing.T) {
			rep, err := conformance.Run(context.Background(), b, t.TempDir())
			if errors.Is(err, backend.ErrToolMissing) {
				t.Skipf("can't run %s here: %v", b.Name(), err)
			}
			if err != nil {
				t.Fatal(err)
			}
			if os.Getenv("CONFORMANCE_DUMP") != "" {
				out, _ := json.MarshalIndent(rep, "", "  ")
				t.Log(string(out))
			}
			for _, p := range rep.Problems {
				t.Error(p)
			}
		})
	}
}

// overclaim is the curl back end claiming more than it can do.
type overclaim struct{ curl.Backend }

func (o overclaim) Caps() plan.Caps {
	c := o.Backend.Caps()
	c.Kinds = append(c.Kinds, "ui")
	c.Subjects = append(c.Subjects, "element")
	c.Features = append(c.Features, "teleport")
	return c
}

// R4: a claim no scenario confirms fails the back end and is named.
func TestOverclaimFails(t *testing.T) {
	rep, err := conformance.Run(context.Background(), overclaim{}, t.TempDir())
	if errors.Is(err, backend.ErrToolMissing) {
		t.Skipf("can't run curl here: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passed {
		t.Fatal("a back end claiming kind ui and feature teleport passed")
	}
	for _, claim := range []string{`"kind ui"`, `"subject element"`, `"feature teleport"`} {
		if !slices.ContainsFunc(rep.Problems, func(p string) bool { return strings.Contains(p, claim) }) {
			t.Errorf("no problem names %s: %q", claim, rep.Problems)
		}
	}
	if !slices.ContainsFunc(rep.Problems, func(p string) bool { return strings.HasPrefix(p, "KS-11: emit") }) {
		t.Errorf("KS-11 ran without an emit problem: %q", rep.Problems)
	}
}

// HONEY-117 R5: the example plugin passes the same suite.
func TestExamplePlugin(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("the example plugin needs python3")
	}
	dir, err := filepath.Abs("../examples/plugins/pyhttp")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p, err := plugin.Find(context.Background(), "pyhttp")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := conformance.Run(context.Background(), p, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, pr := range rep.Problems {
		t.Error(pr)
	}
	if len(rep.Confirmed) == 0 {
		t.Error("the plugin confirmed no claims")
	}
}

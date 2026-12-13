package main

import (
	"fmt"
	"io"
	"runtime/debug"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/spec"
)

// Set at build time by the release (see .goreleaser.yaml):
// -ldflags "-X main.version=1.2.3 -X main.commit=abc123".
var version, commit = "", ""

// schemas are the model versions this build reads and writes. A release
// says which ones it speaks, so a saved Run IR can be matched to a build.
var schemas = map[string]string{"spec": spec.Schema, "plan": plan.Schema, "run": run.Schema}

// buildVersion is the release version, the module version for a
// go install build, or "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

type versionDoc struct {
	Version string            `json:"version"`
	Commit  string            `json:"commit,omitempty"`
	Schemas map[string]string `json:"schemas"`
}

func (a *app) version(args []string) error {
	if _, err := a.flags(newFlags("version"), args); err != nil {
		return err
	}
	d := versionDoc{Version: buildVersion(), Commit: commit, Schemas: schemas}
	return a.result(d, func(w io.Writer) {
		fmt.Fprintf(w, "proofstack %s", d.Version)
		if d.Commit != "" {
			fmt.Fprintf(w, " (%s)", d.Commit)
		}
		fmt.Fprintf(w, "\nschemas: %s, %s, %s\n", d.Schemas["spec"], d.Schemas["plan"], d.Schemas["run"])
	})
}

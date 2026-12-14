package main

import (
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	envschema "github.com/JustinTurkaly/proofstack/schema/envstack"
)

// Set at build time by the release:
// -ldflags "-X main.version=1.2.3 -X main.commit=abc123".
var version, commit = "", ""

// schemas are the documents this build reads and writes.
var schemas = map[string]string{"stack": envschema.Stack, "report": envschema.Report, "factory": envschema.Factory, "dataset": envschema.Dataset}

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
		fmt.Fprintf(w, "envstack %s", d.Version)
		if d.Commit != "" {
			fmt.Fprintf(w, " (%s)", d.Commit)
		}
		fmt.Fprintf(w, "\nschemas: %s, %s, %s, %s\n", d.Schemas["stack"], d.Schemas["report"], d.Schemas["factory"], d.Schemas["dataset"])
	})
}

// schema prints a JSON Schema as is. It is already JSON, so --json
// changes nothing.
func (a *app) schema(args []string) error {
	pos, err := a.flags(newFlags("schema"), args)
	if err != nil {
		return err
	}
	name := "stack"
	switch len(pos) {
	case 0:
	case 1:
		name = pos[0]
	default:
		return badInput("name one schema, like envstack schema report", "too many arguments")
	}
	b, err := envschema.Raw(name)
	if err != nil {
		return badInput("use one of: "+strings.Join(envschema.ShortNames(), ", "), "unknown schema %q", name)
	}
	_, err = a.out.Write(b)
	return err
}

const guideText = `Envstack: a running environment an agent can trust.

Today (M0) envstack only describes itself. Start here:
1. envstack schema stack     the stack file's shape: dependencies from the repo's compose file,
                             the repo's own services, surfaces with health checks, profiles.
2. envstack schema report    what up and health will print with --json.
3. docs/envstack/design.md   the whole design and the milestones.

Rules that already hold, and will hold for every command:
- Add --json. You get exactly one JSON document on stdout; logs go to stderr.
- Errors are {"error":{"code","message","fix"}}. Do what fix says.
- Exit codes: 0 ok, 1 unhealthy, 2 bad input, 3 a tool is missing.
- A command that isn't built yet says which milestone brings it.
`

type guideDoc struct {
	Guide string   `json:"guide"`
	Steps []string `json:"steps"`
}

var guideSteps = []string{"envstack schema stack", "envstack schema report", "envstack version --json"}

func (a *app) guide(args []string) error {
	if _, err := a.flags(newFlags("guide"), args); err != nil {
		return err
	}
	return a.result(guideDoc{Guide: guideText, Steps: guideSteps}, func(w io.Writer) { io.WriteString(w, guideText) })
}

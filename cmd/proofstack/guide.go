package main

import (
	"io"
	"strings"
)

// guideText is what an agent reads on its first call. Keep it short: the
// commands explain the rest with --json and their fix hints.
const guideText = `Proofstack: from requirements to a test plan to evidence that the plan passed.

The loop, one test folder per change:
1. Scope. Write the requirements as EARS lines in spec.md: "- **REQ-1** When <trigger>, the <system> shall <response>."
   Check them with: proofstack spec read --strict spec.md --json
2. Plan. Read the plan schema (proofstack schema plan), then write plan.json: scenarios with ids SC-1, SC-2,
   steps SC-1.1, SC-1.2, and "covers" naming the requirements. Then:
     proofstack validate plan.json --json
     proofstack emit --to hurl -o DIR plan.json --json
     proofstack lint DIR --json            (fix every error before going on)
     proofstack plan -o plan.html DIR
   Share plan.html for review. The plan is approved when proofstack.json says "status": "Approved".
3. Verify. proofstack run --html evidence.html DIR --json
   It returns a summary and only the failing steps, with expected and actual. proofstack show ID DIR --json
   gives one step in full. Fix the code (not the test, unless the test is wrong) and run again.
   For a Go service run under Delve, add --replay NAME=127.0.0.1:PORT to record the code each step ran;
   proofstack replay show DIR STEP --json then gives each line it ran with the values, to find why a step failed.
4. Share. proofstack publish --site site plan.html evidence.html --json gives a stable link for each page.

Lost track? proofstack status DIR --json says where the loop stands and the next command to run.

Rules:
- Add --json to every command. You get exactly one JSON document on stdout; errors are
  {"error":{"code","message","fix"}}. Do what fix says.
- Exit codes: 0 ok, 1 tests failed (or lint/coverage found errors), 2 bad input, 3 a tool is missing.
- Never write secret values into test files, plan.json or proofstack.json. Mark the variable "secret": true and
  pass the value as PROOFSTACK_VAR_<name>.
- After emitting, the native files are the source of truth. Edit them, then proofstack read DIR to see the plan again.
- To keep generated curl scripts out of the repo, emit with --to curl --source-only: DIR gets proofstack.plan.json
  in their place, and every command works the same, making the scripts in a temporary folder when it runs.
- proofstack formats --json lists the test formats and what each can check.
`

type guideDoc struct {
	Guide string   `json:"guide"`
	Steps []string `json:"steps"`
}

// guideSteps is the loop as commands, for agents that read JSON.
var guideSteps = []string{
	"proofstack spec read --strict spec.md --json",
	"proofstack schema plan",
	"proofstack validate plan.json --json",
	"proofstack emit --to hurl -o DIR plan.json --json",
	"proofstack lint DIR --json",
	"proofstack plan -o plan.html DIR",
	"proofstack run --html evidence.html DIR --json",
	"proofstack publish --site site plan.html evidence.html --json",
	"proofstack status DIR --json",
}

func (a *app) guide(args []string) error {
	if _, err := a.flags(newFlags("guide"), args); err != nil {
		return err
	}
	return a.result(guideDoc{Guide: guideText, Steps: guideSteps}, func(w io.Writer) {
		io.WriteString(w, strings.TrimLeft(guideText, "\n"))
	})
}

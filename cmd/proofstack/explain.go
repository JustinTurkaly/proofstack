package main

import (
	"io"
	"strings"

	"github.com/JustinTurkaly/proofstack/internal/explain"
)

// capabilities is everything proofstack can do, by area. explain prints
// it; TestExplainListsEveryCommand fails when a command in dispatch or an
// MCP tool is missing from it, so add a line here with every new command
// or feature.
var capabilities = []explain.Area{
	{Area: "Where things stand", About: "what's done, what's next, and what proves each requirement", Capabilities: []explain.Capability{
		{Command: "status", Usage: "proofstack status [DIR]", About: "where the loop stands for a test folder and the next command to run"},
		{Command: "show", Usage: "proofstack show ID [DIR]", About: "one requirement, scenario or step in full, with its latest result"},
		{Command: "coverage", Usage: "proofstack coverage [--run FILE] DIR", About: "every requirement, what covers it and how it did; exits 1 on gaps"},
		{Command: "coverage", Usage: "proofstack coverage --features DIR", About: "the feature map: user-facing features with no requirement or plan behind them"},
	}},
	{Area: "Specs", About: "requirements in EARS Markdown or Gherkin, read into one shared model", Capabilities: []explain.Capability{
		{Command: "spec read", Usage: "proofstack spec read [--from ears|gherkin] [--strict] FILE...", About: "read requirements into Spec IR, with a suggested rewrite for each line that isn't clean EARS"},
		{Command: "spec write", Usage: "proofstack spec write [--to ears|gherkin] SPEC.json", About: "write Spec IR back out as EARS or Gherkin"},
	}},
	{Area: "Plans and tests", About: "a test plan a person reviews, written out as real tests", Capabilities: []explain.Capability{
		{Command: "emit", Usage: "proofstack emit [--to hurl|curl|xcuitest|NAME] [--source-only] -o DIR PLAN.json", About: "write Plan IR out as native tests: Hurl, bash with curl and jq, the plan and Swift helper for Xcode UI tests, or a plugin such as Playwright; with --to curl, --source-only keeps the plan and makes the scripts at each run"},
		{Command: "read", Usage: "proofstack read [--from FORMAT] DIR", About: "read native test files back into Plan IR, so edits to the tests show in the plan"},
		{Command: "plan", Usage: "proofstack plan -o plan.html DIR", About: "write the plan page for review, as one HTML file; approved when proofstack.json says so"},
		{Command: "lint", Usage: "proofstack lint [--to FORMAT] DIR|PLAN.json", About: "missing or repeated ids, secrets written in files, and steps a format can't run; exits 1 on errors"},
		{Command: "json", Usage: "proofstack json DIR", About: "print a test folder's parsed plan as the page model JSON"},
		{Command: "serve", Usage: "proofstack serve [-addr 127.0.0.1:8088] DIR", About: "browse the plan in a browser and run single steps"},
	}},
	{Area: "Running and evidence", About: "run the tests and show a reviewer what happened", Capabilities: []explain.Capability{
		{Command: "run", Usage: "proofstack run [--vars FILE] [-o FILE] DIR", About: "run the tests and save Run IR; returns a summary and only the failing steps; exits 1 when tests fail"},
		{Command: "run", Usage: "proofstack run --html evidence.html DIR", About: "also write the evidence page: every request and response, SQL rows and data checks, secrets masked"},
		{Command: "run", Usage: "proofstack run --record gif|mp4|png DIR", About: "film browser plans one clip per scenario, or a walkthrough of the evidence page for API plans"},
		{Command: "run", Usage: "proofstack run --replay SERVICE=127.0.0.1:PORT --replay-module MODULE DIR", About: "record the Go code each request ran under Delve, line by line with the values (--replay-entry follows message handlers)"},
		{Command: "run", Usage: "proofstack run [--stack FILE] [--instance NAME] DIR", About: "a plan with a requires block has Envstack bring up what it needs first, through envstack ensure"},
		{Command: "run", Usage: "proofstack run REPORT.xml", About: "turn a JUnit XML report from any other tool into Run IR and an evidence page"},
		{Command: "replay show", Usage: "proofstack replay show [--hop N] DIR STEP", About: "the Go code a step's request ran, recorded with run --replay, across services by hop"},
		{Command: "evidence", Usage: "proofstack evidence [-o FILE] [--plan DIR] RUN.json", About: "write the evidence page for a saved run, with --mutation and --usage files if given"},
	}},
	{Area: "Proof the tests are good", About: "check the tests can fail and the review's findings are real", Capabilities: []explain.Capability{
		{Command: "mutate", Usage: "proofstack mutate --src [REQ-ID,...=]FILE [--fail-weak] DIR", About: "change the code on purpose, one small change at a time, and name requirements whose tests never notice"},
		{Command: "findings", Usage: "proofstack findings [--dir DIR] FINDINGS.json", About: "rerun a proven-only review's findings: keep the ones that still fail, merge shared causes, drop remarks"},
		{Command: "conformance", Usage: "proofstack conformance --format NAME", About: "hold a test format to the kitchen-sink suite; a format that claims more than it does fails"},
	}},
	{Area: "Approved specs and plans", About: "keep what a person approved from changing without them", Capabilities: []explain.Capability{
		{Command: "lock approve", Usage: "proofstack lock approve --by NAME [--mode flexible|strict] PATH...", About: "fingerprint the spec and plan files a person approved in proofstack.lock.json"},
		{Command: "lock check", Usage: "proofstack lock check [--base REF] [--approved-by NAME]", About: "list approved specs and plans a PR changed; in strict mode exits 1 until a person approves"},
	}},
	{Area: "What a PR cost", About: "measured model usage and CI minutes, never estimated", Capabilities: []explain.Capability{
		{Command: "usage collect", Usage: "proofstack usage collect [--branch NAME] [--pr N]", About: "an agent's model calls, tokens and session time for a branch, with the PR's CI minutes"},
		{Command: "usage report", Usage: "proofstack usage report [--by pr|ticket|day|project] [FILE|DIR...]", About: "total usage files to compare cost before and after a change"},
	}},
	{Area: "Pictures", About: "every screen on one page, and what a change did to them", Capabilities: []explain.Capability{
		{Command: "gallery", Usage: "proofstack gallery [-o DIR] [--title TEXT] DIR", About: "put a folder of PNG pictures on one page, grouped and filtered by its pictures.json"},
		{Command: "gallery", Usage: "proofstack gallery --before DIR [--threshold N] DIR", About: "compare each picture with an older one, using Playwright's own picture check, and show before, after and what differs"},
	}},
	{Area: "Sharing", About: "pages with links that never change", Capabilities: []explain.Capability{
		{Command: "publish", Usage: "proofstack publish [--site DIR] [--ticket KEY] PAGE...", About: "copy plan and evidence pages into a static site, with stable links and an index per ticket"},
		{Command: "publish", Usage: "proofstack publish --style NAME PAGE...", About: "publish the pages in another style for this publish only, leaving the repo's choice alone"},
	}},
	{Area: "Page styles", About: "how the plan and evidence pages look", Capabilities: []explain.Capability{
		{Command: "style list", Usage: "proofstack style list", About: "the styles a repo can use (default, light, compact and its own) and which one it uses"},
		{Command: "style use", Usage: "proofstack style use NAME|FILE.css", About: "set the repo's style in proofstack.config.json, so CI and teammates render the same pages"},
		{Command: "style eject", Usage: "proofstack style eject [NAME] [--force]", About: "copy a style into proofstack-styles/ to edit; the copy replaces the built-in in that repo"},
		{Command: "style add", Usage: "proofstack style add --name NAME --sha256 HEX [--use] URL|FILE", About: "download someone else's style once, pinned by its checksum"},
		{Command: "plan", Usage: "proofstack plan --style NAME -o plan.html DIR", About: "render one page in another style without changing the repo's choice; run, evidence and serve take --style too"},
	}},
	{Area: "Formats and models", About: "the shared models and the formats that plug into them", Capabilities: []explain.Capability{
		{Command: "formats", Usage: "proofstack formats", About: "list spec and test formats, built in and proofstack-NAME plugins on PATH, with what each can check"},
		{Command: "validate", Usage: "proofstack validate FILE...", About: "check Spec, Plan, Run IR or replay files against their schemas"},
		{Command: "schema", Usage: "proofstack schema spec|plan|run|replay", About: "print a JSON Schema"},
	}},
	{Area: "For agents", About: "every command answers in one JSON document with --json", Capabilities: []explain.Capability{
		{Command: "explain", Usage: "proofstack explain [TOPIC]", About: "this list; a topic such as replay or lock keeps only what matches"},
		{Command: "guide", Usage: "proofstack guide", About: "the whole loop (scope, plan, verify, share) and its rules in a few lines"},
		{Command: "mcp", Usage: "proofstack mcp", About: "serve the commands as MCP tools over stdio, with the same answers as --json"},
		{Command: "help", Usage: "proofstack help", About: "every command and its flags"},
		{Command: "version", Usage: "proofstack version", About: "this build's version and the schema versions it speaks"},
	}},
}

func (a *app) explain(args []string) error {
	pos, err := a.flags(newFlags("explain"), args)
	if err != nil {
		return err
	}
	tools := map[string]string{}
	for _, t := range mcpTools {
		tools[strings.Join(t.Command, " ")] = t.Name
	}
	topic := strings.Join(pos, " ")
	areas := explain.Filter(explain.WithTools(capabilities, tools), topic)
	if len(areas) == 0 {
		return badInput("run proofstack explain with no topic to see every area", "nothing matches %q", topic)
	}
	d := explain.Doc{
		Tool:  "proofstack",
		About: "from requirements to a test plan to evidence that the plan passed",
		Topic: topic,
		Count: explain.Count(areas),
		Areas: areas,
		More: []string{
			"proofstack guide: the loop in a few lines",
			"proofstack COMMAND --help: a command's flags",
			"envstack explain: what Envstack can do",
		},
	}
	return a.result(d, func(w io.Writer) { explain.Write(w, d) })
}

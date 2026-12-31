// Command proofstack turns specs into test plans, runs them and shows the
// evidence. It is built to be driven by an agent as much as by a person:
// every command takes --json and then prints exactly one JSON document on
// stdout, errors included.
//
//	proofstack status [DIR]                             where the loop stands and what to run next
//	proofstack show ID [DIR]                            one requirement, scenario or step, with its latest result
//	proofstack spec read [--strict] FILE...             read EARS Markdown or Gherkin into Spec IR
//	proofstack spec write [--to gherkin] SPEC.json      write Spec IR back out as EARS or Gherkin
//	proofstack emit [--to hurl] [-o DIR] PLAN.json      write Plan IR out as native test files
//	proofstack read [--from hurl] DIR                   read native test files back into Plan IR
//	proofstack plan [-o plan.html] DIR                  write the plan page as one HTML file
//	proofstack run [-o FILE] [--vars FILE] DIR          run the tests and save Run IR
//	proofstack serve [-addr :8088] DIR                  browse the plan and run single steps
//	proofstack formats                                  list spec and test formats, plugins included
//	proofstack conformance --format NAME                hold a test format to the kitchen-sink suite
//	proofstack validate FILE...                         check Spec, Plan or Run IR files against their schemas
//	proofstack schema NAME                              print a schema: spec, plan or run
//	proofstack lint [--to FORMAT] DIR|PLAN.json         check ids, secrets in files and what a format can run
//	proofstack usage collect|report                     what a PR cost to build: model usage and CI minutes
//	proofstack gallery [--before DIR] DIR               pictures on one page, and what changed since an older set
//	proofstack lock check [--base REF]                  what a PR changed in approved specs and plans
//	proofstack style list|use|eject|add                 pick, edit or download the look of the pages
//	proofstack mutate --src FILE DIR                    change the code on purpose and see which requirements' tests notice
//	proofstack explain [TOPIC]                          everything it can do, by area
//	proofstack guide                                    a short how-to for agents
//	proofstack mcp                                      serve the commands as MCP tools over stdio
//
// Exit codes: 0 ok, 1 tests failed, 2 bad input, 3 a tool is missing.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/gallery"
	"github.com/JustinTurkaly/proofstack/core/record"
	"github.com/JustinTurkaly/proofstack/core/spec"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/formats/test/curl"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
)

func main() {
	os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr))
}

const usageText = `usage: proofstack COMMAND [--json] [flags] [args]

New here? proofstack guide prints the whole loop in a few lines, and
proofstack explain lists everything it can do, by area.

Where things stand:
  status [DIR]                          where the loop stands and the next command to run
  show ID [DIR]                         one requirement, scenario or step in full, with its latest result
  coverage [--spec FILE] [--run FILE] [--features DIR] [--plan] DIR
                                        every requirement, what covers it and how it did; exits 1 on gaps
  coverage --features DIR               user-facing features with no requirement or plan; exits 1 on gaps

Specs:
  spec read [--from ears|gherkin] [--strict] FILE...
                                        read requirements into Spec IR (.feature files are Gherkin)
  spec write [--to ears|gherkin] [-o FILE] SPEC.json
                                        write Spec IR back out

Tests:
  emit [--to FORMAT] [-o DIR] PLAN.json write Plan IR out as test files (default hurl)
  read [--from FORMAT] DIR              read test files back into Plan IR
  plan [-o plan.html] DIR               write the plan page as one HTML file
  run [-o FILE] [--html FILE] [--vars FILE] DIR
                                        run the tests and save Run IR (default DIR/.proofstack/run.json),
                                        and with --html the evidence page too; --replay SERVICE=127.0.0.1:PORT
                                        --replay-module MODULE records each step's Go code under Delve
                                        (--replay-entry SERVICE=REGEX also follows it into message handlers);
                                        a plan with a requires block runs envstack ensure first
                                        (--stack FILE and --instance NAME pick the stack and instance)
  replay show [--run RUN.json] [--hop N] [--from N] [--limit N] DIR STEP
                                        the Go code a step's request ran, recorded with run --replay
  evidence [-o FILE] [--plan DIR] RUN.json
                                        write the evidence page for a saved run
  serve [-addr 127.0.0.1:8088] DIR      browse the plan and run single steps
  lint [--to FORMAT] DIR|PLAN.json     check for missing or repeated ids, secrets written in files, and steps
                                        a format can't run; for a Plan IR file, its shape and setup blocks,
                                        by line; exits 1 on errors
  formats                               list spec and test formats, built in and plugins on PATH
  findings [--dir DIR] [--markdown FILE] FINDINGS.json
                                        rerun a review's findings: keep the ones that still fail, merge shared
                                        root causes, drop remarks; exits 1 while any finding is kept
  conformance --format NAME [--keep DIR]
                                        hold a test format to the kitchen-sink suite; exits 1 on a problem
  mutate --src [REQ-ID,...=]FILE [--max N] [--timeout D] [-o FILE] [--markdown FILE] [--fail-weak] DIR
                                        make small changes to the code the tests cover, one at a time, and rerun
                                        the tests after each; a requirement whose linked tests never fail is
                                        weakly proven (default DIR/.proofstack/mutation.json); run and evidence
                                        take --mutation FILE to show it

What a PR cost to build:
  usage collect [--logs DIR] [--branch NAME] [--pr N] [--ci FILE] [-o FILE] [--markdown FILE]
                                        the agent's model calls, tokens and session time for a branch, read from
                                        its session logs (default ~/.claude/projects), with the PR's CI minutes
                                        from scripts/actions-cost --pr N --json; never estimates (default
                                        usage/BRANCH.json); run and evidence take --usage FILE to show it
  usage report [--by pr|ticket|day|project] [--tz ZONE] [--markdown] [FILE|DIR...]
                                        total usage files (default folder usage) to compare before and after a change

Approved specs and plans:
  lock approve --by NAME [--mode flexible|strict] PATH...
                                        fingerprint the spec and plan files a person approved in proofstack.lock.json
  lock check [--base REF] [--approved-by NAME] [--markdown FILE]
                                        list approved specs and plans a PR added, changed or removed; in strict
                                        mode exits 1 until a person approves them

Pictures:
  gallery [--before DIR] [-o DIR] [--title TEXT] [--threshold N] DIR
                                        put a folder of PNG pictures on one page, grouped by folder or by its
                                        pictures.json; with --before, compare each with the older one and show
                                        before, after and what differs (default folder gallery)

Sharing:
  publish [--site DIR] [--ticket KEY] [--base-url URL] [--style NAME] PAGE...
                                        copy plan and evidence pages into a static site folder (default site),
                                        with stable links and an index page per ticket; --style restyles the
                                        pages for this publish only

Page styles (plan, run --html, evidence, serve and publish all take --style NAME for one run):
  style list                            the styles this repo can use, and which one it uses
  style use NAME|FILE.css               set the repo's style in proofstack.config.json (commit it)
  style eject [NAME] [--force]          copy a built-in style into proofstack-styles/ to edit; it then
                                        replaces the built-in in this repo
  style add --name NAME --sha256 HEX [--use] URL|FILE
                                        download a preset into proofstack-styles/, pinned by its checksum;
                                        pages never fetch anything

For agents:
  explain [TOPIC]                       everything proofstack can do, by area, each with its command;
                                        a topic such as replay keeps only what matches
  guide                                 a short how-to for the whole loop
  mcp                                   serve these commands as MCP tools over stdio (same answers as --json)

Models:
  validate FILE...                      check Spec, Plan, Run IR or replay files against their schemas
  schema spec|plan|run|replay           print a JSON Schema
  version                               this build's version and the schema versions it speaks

--json works with every command: the answer, or the error, is one JSON document on stdout.
Exit codes: 0 ok, 1 tests failed, 2 bad input, 3 a tool is missing.
`

// app is one invocation: where output goes and whether it is JSON.
type app struct {
	out  io.Writer // results
	log  io.Writer // notes for people, never parsed
	json bool
}

// cli runs one command and returns its exit code.
func cli(args []string, stdout, stderr io.Writer) int {
	a := &app{out: stdout, log: stderr}
	args, a.json = takeJSONFlag(args)
	err := a.dispatch(args)
	if err == nil {
		return 0
	}
	e := asCLIError(err)
	if e.shown {
		return e.Code
	}
	if a.json {
		a.writeJSON(map[string]any{"error": e})
	} else {
		term.For(stderr).Error(stderr, "proofstack", e.Message, e.Fix)
	}
	return e.Code
}

func (a *app) dispatch(args []string) error {
	if len(args) == 0 {
		return badInput("run proofstack help to see the commands", "no command given")
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		return a.help()
	case "status":
		return a.status(args)
	case "show":
		return a.show(args)
	case "coverage":
		return a.coverage(args)
	case "spec":
		return a.spec(args)
	case "emit":
		return a.emit(args)
	case "read":
		return a.read(args)
	case "plan":
		return a.plan(args)
	case "run":
		return a.run(args)
	case "replay":
		return a.replayCmd(args)
	case "serve":
		return a.serve(args)
	case "evidence":
		return a.evidence(args)
	case "json":
		return a.pageModel(args)
	case "conformance":
		return a.conformance(args)
	case "formats":
		return a.formats(args)
	case "guide":
		return a.guide(args)
	case "explain":
		return a.explain(args)
	case "mcp":
		return a.mcp(args)
	case "lint":
		return a.lint(args)
	case "mutate":
		return a.mutateCmd(args)
	case "findings":
		return a.findingsCmd(args)
	case "usage":
		return a.usageCmd(args)
	case "lock":
		return a.lockCmd(args)
	case "gallery":
		return a.gallery(args)
	case "publish":
		return a.publish(args)
	case "style":
		return a.styleCmd(args)
	case "validate":
		return a.validate(args)
	case "schema":
		return a.schema(args)
	case "version", "--version":
		return a.version(args)
	}
	return badInput("run proofstack help to see the commands", "unknown command %q", cmd)
}

func (a *app) help() error {
	if a.json {
		return a.writeJSON(map[string]string{"usage": usageText})
	}
	_, err := io.WriteString(a.out, usageText)
	return err
}

// takeJSONFlag pulls --json out of the arguments wherever it is, so every
// command takes it the same way.
func takeJSONFlag(args []string) ([]string, bool) {
	var out []string
	on := false
	for i, s := range args {
		if s == "--" {
			out = append(out, args[i:]...)
			break
		}
		switch s {
		case "--json", "-json", "--json=true", "-json=true":
			on = true
		case "--json=false", "-json=false":
			on = false
		default:
			out = append(out, s)
		}
	}
	return out, on
}

// result prints doc as JSON in --json mode and calls human otherwise.
func (a *app) result(doc any, human func(w io.Writer)) error {
	if a.json {
		return a.writeJSON(doc)
	}
	human(a.out)
	return nil
}

func (a *app) writeJSON(doc any) error {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

// flags parses a command's flags. Flags may come before or after the
// positional arguments, which are returned in order.
func (a *app) flags(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		err := fs.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(a.out, "flags for proofstack %s:\n", fs.Name())
			fs.SetOutput(a.out)
			fs.PrintDefaults()
			return nil, &cliError{Code: 0, shown: true}
		}
		if err != nil {
			return nil, badInput("run proofstack help to see each command's flags", "%s: %v", fs.Name(), err)
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func newFlags(name string) *flag.FlagSet {
	return flag.NewFlagSet(name, flag.ContinueOnError)
}

// cliError is an error with an exit code and a hint on what to do about it.
type cliError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
	shown   bool   // the command already printed its answer; only the exit code is left
}

func (e *cliError) Error() string { return e.Message }

// badInput is an error in what the command was given. It exits 2.
func badInput(fix, format string, args ...any) *cliError {
	return &cliError{Code: 2, Message: fmt.Sprintf(format, args...), Fix: fix}
}

// done ends a command whose answer is already printed with a non-zero code:
// 1 for failing tests, 2 for input with problems.
func done(code int) *cliError { return &cliError{Code: code, shown: true} }

func asCLIError(err error) *cliError {
	var e *cliError
	if errors.As(err, &e) {
		return e
	}
	var pe *fs.PathError
	var se *spec.SyntaxError
	var pluginErr *plugin.Error
	switch {
	case errors.As(err, &se):
		return badInput(fmt.Sprintf("fix line %d, column %d of %s, then read it again", se.Line, se.Column, se.Path), "%v", err)
	case errors.Is(err, hurl.ErrNoHurl):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install Hurl " + hurl.PinnedVersion + " (https://hurl.dev) on PATH, let Proofstack fetch it (take fetch out of PROOFSTACK_HURL_SKIP), or start Docker so it can run the Hurl image"}
	case errors.Is(err, sqlrun.ErrNoEnvstack):
		return &cliError{Code: 3, Message: err.Error() + ", so no step ran", Fix: "install envstack (go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest) and put it on PATH, or take the seed steps out"}
	case errors.Is(err, curl.ErrNoTools):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install bash, curl and jq and make sure they are on PATH"}
	case errors.Is(err, record.ErrNoPlayer):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install the Playwright adapter (adapters/playwright: npm ci, npx playwright install chromium) and put proofstack-playwright on PATH"}
	case errors.Is(err, record.ErrNoFFmpeg):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install ffmpeg and make sure it is on PATH, or record with --record png"}
	case errors.Is(err, gallery.ErrNoAdapter):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install the Playwright adapter (adapters/playwright: npm ci) and put proofstack-playwright on PATH"}
	case errors.Is(err, backend.ErrToolMissing):
		return &cliError{Code: 3, Message: err.Error(), Fix: "install what the plugin needs; the message says what"}
	case errors.As(err, &pluginErr):
		return &cliError{Code: 2, Message: err.Error(),
			Fix: fmt.Sprintf("run %s%s %s yourself to see what it does; docs/plugins.md is the protocol", plugin.Prefix, pluginErr.Plugin, pluginErr.Command)}
	case errors.Is(err, hurl.ErrNoTests), errors.Is(err, curl.ErrNoTests), errors.Is(err, errNoTests):
		return badInput("give the folder that holds the tests, or run proofstack status to see what to do next", "%v", err)
	case errors.Is(err, curl.ErrEdited):
		return badInput("change the Plan IR and run proofstack emit --to curl again", "%v", err)
	case errors.Is(err, curl.ErrBadSource):
		return badInput("fix the file (proofstack lint checks it like any Plan IR file), or emit it again with --to curl --source-only", "%v", err)
	case errors.Is(err, curl.ErrBoth):
		return badInput("delete the one you don't want: the scripts proofstack emit wrote, or "+curl.SourceFile, "%v", err)
	case errors.Is(err, curl.ErrSavedScripts):
		return badInput("switch the folder first with proofstack emit --to curl --source-only DIR, or delete its scripts", "%v", err)
	case errors.Is(err, curl.ErrOtherRuntime):
		return badInput("emit the scripts again with proofstack emit --to curl, or delete that file if nothing else uses it", "%v", err)
	case errors.Is(err, curl.ErrBadScript):
		return badInput("emit the scripts again from the Plan IR with proofstack emit --to curl", "%v", err)
	case errors.Is(err, fs.ErrNotExist):
		return badInput("check the path; folders and files are relative to where you run proofstack", "%v", err)
	case errors.As(err, &pe):
		return badInput("check the path and its permissions", "%v", err)
	case isJSONError(err):
		return badInput("check that the file is the JSON it should be; proofstack schema NAME prints the shape", "%v", err)
	}
	return &cliError{Code: 1, Message: err.Error(), Fix: "if this looks like a bug, open an issue with the command you ran"}
}

func isJSONError(err error) bool {
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	return errors.As(err, &se) || errors.As(err, &te)
}

// oneDir takes the single folder a command works on. With none, it is the
// current folder when allowed.
func oneDir(pos []string, orDot bool) (string, error) {
	switch {
	case len(pos) == 1:
		return filepath.Clean(pos[0]), nil
	case len(pos) == 0 && orDot:
		return ".", nil
	}
	return "", badInput("give the folder that holds the .hurl files, such as tests/e2e/campaign-sync", "give exactly one folder of test files")
}

// readJSONFile reads a model file and checks its schema field.
func readJSONFile(path, wantSchema string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return badInput("give a JSON file written by proofstack, or check it with proofstack validate", "%s is not JSON: %v", path, err)
	}
	if head.Schema != wantSchema {
		return badInput(fmt.Sprintf("give a file with \"schema\": %q", wantSchema), "%s has schema %q, not %q", path, head.Schema, wantSchema)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return badInput("check the file with proofstack validate", "%s: %v", path, err)
	}
	return nil
}

func plural(n int, one string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %ss", n, strings.TrimSuffix(one, "s"))
}

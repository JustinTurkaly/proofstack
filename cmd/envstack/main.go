// Command envstack starts a repo's running environment, checks that every
// part and surface is healthy, and hands the addresses to Proofstack.
//
// This is the M0 skeleton: the command already answers the way agents
// need (one JSON document with --json, errors with a fix, documented exit
// codes), and the commands that start things arrive milestone by
// milestone. See docs/envstack/design.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/term"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// Exit codes, the same as Proofstack's.
const (
	exitOK          = 0
	exitUnhealthy   = 1
	exitBadInput    = 2
	exitToolMissing = 3
)

func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

// stdin is what exec's command and data insert - read. envstack mcp
// empties it, because its own stdin carries the protocol.
var stdin io.Reader = os.Stdin

type app struct {
	out  io.Writer // the answer: one JSON document with --json
	log  io.Writer // progress and anything else, never JSON
	json bool
	live *term.Live // progress on log: spinners on a terminal, plain lines otherwise
}

func cli(args []string, stdout, stderr io.Writer) int {
	a := &app{out: stdout, log: stderr}
	var bad string
	args, a.json, bad = takeJSONFlag(args)
	var err error
	if bad != "" {
		err = badInput("use --json, or --json=false", "%s: --json takes true or false", bad)
	} else {
		a.live = term.NewLive(stderr, "envstack: ", !a.json)
		err = a.dispatch(args)
	}
	if a.live != nil {
		a.live.Stop(err == nil)
	}
	if err == nil {
		return exitOK
	}
	e := asCLIError(err)
	if e.shown {
		return e.Code
	}
	if a.json {
		_ = a.writeJSON(map[string]any{"error": e})
	} else {
		term.For(stderr).Error(stderr, "envstack", e.Message, e.Fix)
		for _, p := range e.Problems {
			fmt.Fprintf(stderr, "  %s\n", p)
		}
	}
	return e.Code
}

func (a *app) dispatch(args []string) error {
	if len(args) == 0 {
		return badInput("run envstack help to see the commands", "no command given")
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		return a.help(args)
	case "version", "--version":
		return a.version(args)
	case "schema":
		return a.schema(args)
	case "guide":
		return a.guide(args)
	case "explain":
		return a.explain(args)
	case "up":
		return a.up(args)
	case "down":
		return a.down(args)
	case "status":
		return a.status(args)
	case "logs":
		return a.logs(args)
	case "env":
		return a.env(args)
	case "tools":
		return a.tools(args)
	case "exec":
		return a.exec(args)
	case "health":
		return a.health(args)
	case "ensure":
		return a.ensure(args)
	case "restart":
		return a.restart(args)
	case "reset":
		return a.reset(args)
	case "data":
		return a.data(args)
	case "plan":
		return a.planCmd(args)
	case "profiles":
		return a.profilesCmd(args)
	case "config":
		return a.configCmd(args)
	case "compose":
		return a.composeCmd(args)
	case "conformance":
		return a.conformance(args)
	case "doctor":
		return a.doctor(args)
	case "hook":
		return a.hook(args)
	case "init":
		return a.initCmd(args)
	case "lint":
		return a.lint(args)
	case "mcp":
		return a.mcp(args)
	case "__stub":
		return a.stubCmd(args)
	}
	if m, ok := planned[cmd]; ok {
		return &cliError{Code: exitBadInput,
			Message: fmt.Sprintf("envstack %s isn't built yet; it comes in %s", cmd, m),
			Fix:     "see the milestones in docs/envstack/design.md; for now run envstack help for what works"}
	}
	return badInput("run envstack help to see the commands", "unknown command %q", cmd)
}

// planned are the commands in the design that later milestones build, so
// an agent that tries one learns when it lands instead of a bare "unknown".
var planned = map[string]string{}

const usageText = `envstack: start a repo's running environment and prove it's healthy.

Works now:
  envstack version [--json]          the version, commit and schema versions
  envstack doctor [--file F]         check this machine can run the stack and its plans:
                                     Go, Docker and Compose, git, Hurl, curl, jq, Node,
                                     Proofstack,
                                     the stack file, the env vars it needs and its fixed
                                     ports; exits 1 if anything up needs is missing
  envstack schema [stack|report|factory]
                                     print a JSON Schema (default: stack)
  envstack up [--file F] [--instance NAME|auto] [--ports fixed|auto] [--wait 5m]
              [--profile P | --requires FILE]
                                     start the dependencies with Compose and the services on
                                     the host, check them, and print the health report;
                                     a profile or a plan's requires block picks the parts
                                     and runs each real, as a mock or as a stub;
                                     --ports auto gives every part a free port, so
                                     instances run side by side
  envstack up --driver auto|docker|native
                                     native runs the dependencies as local processes
                                     from their native: blocks; auto picks native when
                                     no Docker daemon answers and every one has a block;
                                     native: { recipe: postgres|redis|pulsar|wiremock }
                                     runs a well-known server with no command of your own
  envstack up --dry-run              check the stack file and print what up would start
  envstack plan [--profile P | --requires FILE]
                                     the parts an environment needs, each with its mode and
                                     why, starting nothing
  envstack profiles                  the stack file's profiles and what each starts
  envstack config show NAME [--diff] the config file Envstack wrote for a service, or with
                                     --diff what changed from the committed one
  envstack compose show|write|eject [--file F]
                                     for a stack file with no compose: of its own, print or
                                     write compose.envstack.yaml from its presets and images
                                     (up writes it too), or eject it so the repo owns it
  envstack down [--keep-data]        stop the services and the instance's Compose project;
                                     --keep-data keeps the volumes and the saved points
  envstack status                    what is running for an instance, every other instance,
                                     and what to run next
  envstack ensure --requires FILE|JSON
                                     make the instance match a plan's requires block: start
                                     what isn't up in that shape, load or reset the dataset,
                                     print the vars; exits 1 with the health report
  envstack health                    check every part and surface again, restarting nothing;
                                     exits 1 when anything fails
  envstack restart NAME              build and start one host service again, then check it
                                     and every surface
  envstack reset                     put every store back to the reset point that up saved
                                     once the stack was healthy, or the last data load
                                     saved, then check it all again,
                                     restarting nothing
  envstack data snapshot NAME        save the stores as point NAME
  envstack data restore NAME         put the stores back to point NAME, then check it all
  envstack data stores               list the stores: Postgres tables, Redis, mocks, services
  envstack data schema STORE         one store's fields, keys, enums and references
  envstack data insert STORE RECORD  write a JSON record (or a list, or - for stdin) and
                                     print it as the store kept it; exits 2 if refused
  envstack data clear STORE          empty one store
  envstack data factories            list the factories in envstack/factories/*.yaml
  envstack data make FACTORY[:TRAIT,...] [--set FIELD=VALUE]... [--count N] [--as NAME]
              [--seed N] [--now TIME]
                                     make records from a factory, its refs and also records;
                                     --as keeps it for ${NAME.FIELD}; the same seed makes
                                     the same records
  envstack data datasets             list the datasets in envstack/datasets/*.yaml
  envstack data load NAME [--seed N] [--now TIME]
                                     go back to the data up started with, load the dataset
                                     and its includes, save it as the reset point, and add
                                     its outputs to the vars file
  envstack data infer [--force]      draft a factory per table, per topic with a registered
                                     schema and per POST in a service's openapi: file, into
                                     envstack/factories; lists every guess
  envstack data lint                 check every factory against the live schemas: fields,
                                     refs, allowed values, required columns
  envstack conformance store NAME --url ADDRESS [--path PATH]
                                     run the suite every store passes against the store
                                     plugin envstack-store-NAME on PATH; clears PATH's data
  envstack logs NAME [--tail N]      one part's last log lines, container or host service
  envstack env [--format dotenv|json|shell]
                                     the healthy instance's outputs, for Proofstack or a shell
  envstack exec -- CMD               run CMD with the outputs as PROOFSTACK_VAR_* and the
                                     pinned tools first on PATH; exits with CMD's code
  envstack tools                     fetch the stack file's pinned tools and list them
  envstack init [--dir D] [--force] [--dry-run] [--hook=false] [--evidence-style NAME]
                                     draft envstack.yaml from the repo's compose file,
                                     healthchecks, cmd/ folders, config and .env files (and a
                                     compose file when there is none); lists every guess and
                                     what it couldn't settle; never overwrites without --force;
                                     adds the session start hook to .claude/settings.json;
                                     --evidence-style sets the look of Proofstack's evidence
                                     pages in proofstack.config.json (asked at a terminal)
  envstack hook session-start [--wait 2m] [--driver auto]
                                     get a coding session's stack ready: the doctor's checks,
                                     the instance kept when healthy or else started, and a
                                     short summary; always exits 0; ENVSTACK_SESSION_START=off
                                     turns it off, =doctor runs the checks only
  envstack hook install [--dir D] [--dry-run]
                                     add that hook to the repo's .claude/settings.json,
                                     keeping the rest of the file
  envstack lint [--file F] [--strict]
                                     check the stack file: schema errors, unknown references,
                                     missing ready checks, dependencies with no healthcheck,
                                     parts no surface covers, secrets in values; each with a
                                     fix; exits 2 on errors (and on warnings with --strict)
  envstack mcp                       serve every command as an MCP tool over stdio, answering
                                     with the same JSON as --json
  envstack explain [TOPIC]           everything envstack can do, by area, each with its
                                     command; a topic such as data keeps only what matches
  envstack guide [--json]            the loop and its rules, in under 30 lines
  envstack help                      this list

Every command takes --json: one JSON document on stdout, logs on stderr,
errors as {"error":{"code","message","fix"}}.
Exit codes: 0 ok, 1 unhealthy, 2 bad input, 3 a tool is missing.
`

func (a *app) help(args []string) error {
	if _, err := a.flags(newFlags("help"), args); err != nil {
		return err
	}
	if a.json {
		return a.writeJSON(map[string]string{"usage": usageText})
	}
	_, err := io.WriteString(a.out, usageText)
	return err
}

// takeJSONFlag pulls --json out of the arguments wherever it is, so every
// command takes it the same way. --json=VALUE takes what the flag package
// takes (1, t, true, 0, f, false...); a value that isn't one comes back as
// bad, and JSON is on so the error that follows is JSON. Arguments after
// -- are left alone.
func takeJSONFlag(args []string) (rest []string, on bool, bad string) {
	for i, s := range args {
		if s == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if s == "--json" || s == "-json" {
			on = true
			continue
		}
		v, ok := strings.CutPrefix(s, "--json=")
		if !ok {
			v, ok = strings.CutPrefix(s, "-json=")
		}
		if ok {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return rest, true, s
			}
			on = b
			continue
		}
		rest = append(rest, s)
	}
	return rest, on, ""
}

// result prints doc as JSON in --json mode and calls human otherwise.
func (a *app) result(doc any, human func(w io.Writer)) error {
	if a.live != nil {
		a.live.Stop(true)
	}
	if a.json {
		return a.writeJSON(doc)
	}
	human(a.out)
	return nil
}

func (a *app) writeJSON(doc any) error {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

func newFlags(name string) *flag.FlagSet { return flag.NewFlagSet(name, flag.ContinueOnError) }

// flags parses a command's flags, before or after its positional
// arguments, and returns the positional ones in order.
func (a *app) flags(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		err := fs.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			return nil, a.flagHelp(fs)
		}
		if err != nil {
			return nil, badInput("run envstack help to see each command's flags", "%s: %v", fs.Name(), err)
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

type flagDoc struct {
	Name    string `json:"name"`
	Usage   string `json:"usage"`
	Default string `json:"default,omitempty"`
}

// flagHelp answers -h for one command: its flags, as one JSON document
// with --json.
func (a *app) flagHelp(fs *flag.FlagSet) error {
	if a.json {
		flags := []flagDoc{}
		fs.VisitAll(func(f *flag.Flag) { flags = append(flags, flagDoc{f.Name, f.Usage, f.DefValue}) })
		if err := a.writeJSON(map[string]any{"command": fs.Name(), "flags": flags}); err != nil {
			return err
		}
		return &cliError{Code: exitOK, shown: true}
	}
	fmt.Fprintf(a.out, "flags for envstack %s:\n", fs.Name())
	fs.SetOutput(a.out)
	fs.PrintDefaults()
	return &cliError{Code: exitOK, shown: true}
}

// cliError is what every failing command returns. Its JSON form is the
// error document agents read.
type cliError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
	// Problems lists everything wrong with a stack file, each with its
	// file and line, so an agent can fix them all in one pass.
	Problems []stackfile.Problem `json:"problems,omitempty"`
	shown    bool                // the command already printed its answer
}

func (e *cliError) Error() string { return e.Message }

func badInput(fix, format string, args ...any) *cliError {
	return &cliError{Code: exitBadInput, Message: fmt.Sprintf(format, args...), Fix: fix}
}

// errToolMissing wraps the error of a command that needs a tool, such as
// docker, that isn't installed. Later milestones return it.
type errToolMissing struct {
	tool, fix string
}

func (e *errToolMissing) Error() string { return e.tool + " is not installed or not on PATH" }

// errUnhealthy is a stack that started but failed its checks; the report
// is already printed, so only the exit code is left.
var errUnhealthy = &cliError{Code: exitUnhealthy, shown: true}

func asCLIError(err error) *cliError {
	var e *cliError
	if errors.As(err, &e) {
		return e
	}
	if e := stackError(err); e != nil {
		return e
	}
	var tm *errToolMissing
	if errors.As(err, &tm) {
		return &cliError{Code: exitToolMissing, Message: err.Error(), Fix: tm.fix}
	}
	msg := err.Error()
	if msg == "" {
		msg = "failed"
	}
	// Commands wrap the errors they expect; anything else is most likely
	// the machine (a full disk, a closed pipe), not the command line.
	return &cliError{Code: exitBadInput, Message: strings.TrimSpace(msg),
		Fix: "check what the message names (files, disk, permissions) before changing the command; envstack help lists the commands and flags"}
}

// defaultFile is the stack file a command reads when --file isn't given:
// ENVSTACK_FILE when set, so a tool that runs envstack for a plan (like a
// Proofstack seed step) can point it at the right stack.
func defaultFile() string {
	if f := os.Getenv("ENVSTACK_FILE"); f != "" {
		return f
	}
	return stackfile.DefaultName
}

// defaultInstance is the instance a command uses when --instance isn't
// given: ENVSTACK_INSTANCE when set (envstack exec sets it), else "main".
func defaultInstance() string {
	if n := os.Getenv("ENVSTACK_INSTANCE"); n != "" {
		return n
	}
	return "main"
}

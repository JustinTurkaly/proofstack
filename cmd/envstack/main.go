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
	"strings"
)

// Exit codes, the same as Proofstack's.
const (
	exitOK          = 0
	exitUnhealthy   = 1
	exitBadInput    = 2
	exitToolMissing = 3
)

func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

type app struct {
	out  io.Writer // the answer: one JSON document with --json
	log  io.Writer // progress and anything else, never JSON
	json bool
}

func cli(args []string, stdout, stderr io.Writer) int {
	a := &app{out: stdout, log: stderr}
	args, a.json = takeJSONFlag(args)
	err := a.dispatch(args)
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
		fmt.Fprintf(stderr, "envstack: %s\n", e.Message)
		if e.Fix != "" {
			fmt.Fprintf(stderr, "  fix: %s\n", e.Fix)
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
var planned = map[string]string{
	"up":       "M1 (Compose and host services)",
	"down":     "M1 (Compose and host services)",
	"status":   "M1 (Compose and host services)",
	"logs":     "M1 (Compose and host services)",
	"health":   "M2 (health report)",
	"restart":  "M2 (health report)",
	"plan":     "M3 (profiles, modes and service config)",
	"profiles": "M3 (profiles, modes and service config)",
	"config":   "M3 (profiles, modes and service config)",
	"reset":    "M4 (instances and reset)",
	"data":     "M5 (stores, factories and datasets)",
	"env":      "M6 (Proofstack integration)",
	"exec":     "M6 (Proofstack integration)",
	"tools":    "M6 (Proofstack integration)",
	"ensure":   "M6 (Proofstack integration)",
	"compose":  "M7 (generated compose file)",
	"init":     "M8 (skills and v0.1.0)",
	"lint":     "M8 (skills and v0.1.0)",
	"mcp":      "M8 (skills and v0.1.0)",
}

const usageText = `envstack: start a repo's running environment and prove it's healthy.

Works now:
  envstack version [--json]          the version, commit and schema versions
  envstack schema [stack|report]     print a JSON Schema (default: stack)
  envstack guide [--json]            a short how-to for agents
  envstack help                      this list

Coming, by milestone (docs/envstack/design.md):
  M1  up, down, status, logs
  M2  health, restart
  M3  plan, profiles, config show
  M4  reset
  M5  data load|make|snapshot|restore|infer|lint
  M6  env, exec, tools, ensure
  M7  compose write|eject
  M8  init, lint, mcp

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
// command takes it the same way. Arguments after -- are left alone.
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

func newFlags(name string) *flag.FlagSet { return flag.NewFlagSet(name, flag.ContinueOnError) }

// flags parses a command's flags, before or after its positional
// arguments, and returns the positional ones in order.
func (a *app) flags(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		err := fs.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(a.out, "flags for envstack %s:\n", fs.Name())
			fs.SetOutput(a.out)
			fs.PrintDefaults()
			return nil, &cliError{Code: exitOK, shown: true}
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

// cliError is what every failing command returns. Its JSON form is the
// error document agents read.
type cliError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
	shown   bool   // the command already printed its answer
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
	var tm *errToolMissing
	if errors.As(err, &tm) {
		return &cliError{Code: exitToolMissing, Message: err.Error(), Fix: tm.fix}
	}
	msg := err.Error()
	if msg == "" {
		msg = "failed"
	}
	return &cliError{Code: exitBadInput, Message: strings.TrimSpace(msg),
		Fix: "read the message; run envstack help if the command or its flags are wrong"}
}

package main

import (
	"io"
	"strings"

	"github.com/JustinTurkaly/proofstack/internal/explain"
)

// capabilities is everything envstack can do, by area. explain prints it;
// TestExplainListsEveryCommand fails when a command in dispatch or an MCP
// tool is missing from it, so add a line here with every new command or
// feature.
var capabilities = []explain.Area{
	{Area: "Set up", About: "get a repo and a machine ready for Envstack", Capabilities: []explain.Capability{
		{Command: "doctor", Usage: "envstack doctor [--file F]", About: "check this machine can run the stack and its plans: Go, Docker and Compose, git, Hurl, curl, jq, Node, Proofstack, env vars and fixed ports"},
		{Command: "init", Usage: "envstack init [--dir D] [--dry-run] [--hook=false]", About: "draft envstack.yaml from the repo's compose file, cmd/ folders, config and .env files, listing every guess, and add the Claude Code session start hook"},
		{Command: "hook session-start", Usage: "envstack hook session-start [--file F] [--wait 2m]", About: "the Claude Code session start hook: run the setup check, keep or start the stack and print a short ready summary; ENVSTACK_SESSION_START=off or doctor turns it off or limits it to the check"},
		{Command: "hook install", Usage: "envstack hook install [--dir D] [--dry-run]", About: "add the session start hook to the repo's .claude/settings.json, keeping the rest of the file"},
		{Command: "lint", Usage: "envstack lint [--file F] [--strict]", About: "check the stack file: schema errors, unknown references, missing ready checks, secrets in values, each with a fix"},
		{Command: "compose", Usage: "envstack compose show|write|eject", About: "for a stack file with no compose file, print or write compose.envstack.yaml from its presets, or hand it to the repo"},
		{Command: "tools", Usage: "envstack tools", About: "fetch the stack file's pinned tools, such as Hurl, and list them"},
	}},
	{Area: "Start and stop", About: "bring the real system up, healthy, and take it down", Capabilities: []explain.Capability{
		{Command: "up", Usage: "envstack up [--file F] [--wait 5m]", About: "start the dependencies with Compose and the services on the host, check them, and print the health report"},
		{Command: "up", Usage: "envstack up --profile P | --requires FILE", About: "start only what a profile or a plan's requires block needs, each part real, a mock or a stub"},
		{Command: "up", Usage: "envstack up --instance NAME|auto --ports auto", About: "give every part a free port, so instances run side by side for parallel agents"},
		{Command: "up", Usage: "envstack up --driver auto|docker|native", About: "run dependencies as local processes with no Docker; recipe: postgres, redis, pulsar or wiremock needs no command of your own"},
		{Command: "up", Usage: "envstack up --dry-run", About: "check the stack file and print what up would start, starting nothing"},
		{Command: "plan", Usage: "envstack plan [--profile P | --requires FILE]", About: "the parts an environment needs, each with its mode and why, starting nothing"},
		{Command: "profiles", Usage: "envstack profiles", About: "the stack file's profiles and what each starts"},
		{Command: "ensure", Usage: "envstack ensure --requires FILE|JSON", About: "make the instance match a plan's requires block, load its dataset and print the vars; proofstack run calls it"},
		{Command: "down", Usage: "envstack down [--keep-data]", About: "stop the services and the instance's Compose project"},
	}},
	{Area: "Check and fix", About: "know what's healthy, and why not when it isn't", Capabilities: []explain.Capability{
		{Command: "status", Usage: "envstack status", About: "what is running for an instance, every other instance, and what to run next"},
		{Command: "health", Usage: "envstack health", About: "check every part and surface again, restarting nothing; exits 1 when anything fails, naming the first failure"},
		{Command: "restart", Usage: "envstack restart NAME", About: "build and start one host service again, then check it and every surface"},
		{Command: "logs", Usage: "envstack logs NAME [--tail N]", About: "one part's last log lines, container or host service"},
		{Command: "config show", Usage: "envstack config show NAME [--diff]", About: "the config file Envstack wrote for a service, or what changed from the committed one"},
	}},
	{Area: "Data", About: "reset, seed and read every store the same way", Capabilities: []explain.Capability{
		{Command: "reset", Usage: "envstack reset", About: "put every store back to the point saved once the stack was healthy, with no restart"},
		{Command: "data snapshot", Usage: "envstack data snapshot NAME", About: "save the stores as point NAME"},
		{Command: "data restore", Usage: "envstack data restore NAME", About: "put the stores back to point NAME, then check it all"},
		{Command: "data stores", Usage: "envstack data stores", About: "list the stores: Postgres tables, Redis, Pulsar topics, mocks, store plugins"},
		{Command: "data schema", Usage: "envstack data schema STORE", About: "one store's fields, keys, enums and references"},
		{Command: "data insert", Usage: "envstack data insert STORE RECORD", About: "write a JSON record and print it as the store kept it; exits 2 if refused"},
		{Command: "data clear", Usage: "envstack data clear STORE", About: "empty one store"},
		{Command: "data factories", Usage: "envstack data factories", About: "list the factories in envstack/factories/*.yaml"},
		{Command: "data make", Usage: "envstack data make FACTORY[:TRAIT,...] [--count N] [--seed N]", About: "make records from a factory, its refs and traits; the same seed makes the same records"},
		{Command: "data datasets", Usage: "envstack data datasets", About: "list the datasets in envstack/datasets/*.yaml"},
		{Command: "data load", Usage: "envstack data load NAME [--seed N]", About: "load a dataset and its includes, save it as the reset point and add its outputs to the vars"},
		{Command: "data infer", Usage: "envstack data infer [--force]", About: "draft a factory per table, topic schema and POST in a service's openapi file, listing every guess"},
		{Command: "data lint", Usage: "envstack data lint", About: "check every factory against the live schemas: fields, refs, allowed values, required columns"},
		{Command: "conformance", Usage: "envstack conformance store NAME --url ADDRESS", About: "run the suite every store passes against a store plugin envstack-store-NAME on PATH"},
	}},
	{Area: "Run things against it", About: "hand the stack's addresses to tests and tools", Capabilities: []explain.Capability{
		{Command: "env", Usage: "envstack env [--format dotenv|json|shell]", About: "the healthy instance's outputs, for Proofstack or a shell"},
		{Command: "exec", Usage: "envstack exec -- CMD", About: "run CMD with the outputs as PROOFSTACK_VAR_* and the pinned tools first on PATH, such as proofstack run"},
	}},
	{Area: "For agents", About: "every command answers in one JSON document with --json", Capabilities: []explain.Capability{
		{Command: "explain", Usage: "envstack explain [TOPIC]", About: "this list; a topic such as data or native keeps only what matches"},
		{Command: "guide", Usage: "envstack guide", About: "the loop (up, check, fix, exec, down) and its rules in under 30 lines"},
		{Command: "mcp", Usage: "envstack mcp", About: "serve every command as an MCP tool over stdio, with the same answers as --json"},
		{Command: "help", Usage: "envstack help", About: "every command and its flags"},
		{Command: "schema", Usage: "envstack schema [stack|report|factory|dataset]", About: "print a JSON Schema"},
		{Command: "version", Usage: "envstack version", About: "the version, commit and schema versions"},
	}},
}

func (a *app) explain(args []string) error {
	pos, err := a.flags(newFlags("explain"), args)
	if err != nil {
		return err
	}
	tools := map[string]string{}
	for _, t := range mcpTools {
		var words []string
		for _, w := range t.Command {
			if !strings.HasPrefix(w, "-") {
				words = append(words, w)
			}
		}
		tools[strings.Join(words, " ")] = t.Name
	}
	topic := strings.Join(pos, " ")
	areas := explain.Filter(explain.WithTools(capabilities, tools), topic)
	if len(areas) == 0 {
		return badInput("run envstack explain with no topic to see every area", "nothing matches %q", topic)
	}
	d := explain.Doc{
		Tool:  "envstack",
		About: "start a repo's running environment and prove it's healthy",
		Topic: topic,
		Count: explain.Count(areas),
		Areas: areas,
		More: []string{
			"envstack guide: the loop in under 30 lines",
			"envstack help: every command and its flags",
			"proofstack explain: what Proofstack can do",
		},
	}
	return a.result(d, func(w io.Writer) { explain.Write(w, d) })
}

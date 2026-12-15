# Envstack init, lint, guide, schema and mcp

These are the commands that let an agent set up and use Envstack on a new repo without reading the docs. `init` drafts a stack file from what a repo already has, `lint` says what will likely break, `guide` and `schema` explain the loop and the files, and `mcp` serves every command to an agent over stdio. This plan runs them against two small repos, a stack file with problems and a one-service stack.

## Requirements

- **REQ-1** When init runs in a repo with a compose file, the envstack CLI shall draft an envstack.yaml from its compose services and healthchecks, its cmd/ folders and its .env files, and list what it found, what it guessed and what it couldn't settle, each with a fix.
- **REQ-2** Where the repo has no compose file, the envstack CLI shall define the dependencies in the stack file with presets or official images, so Envstack writes the compose file from it, with a healthcheck for each.
- **REQ-3** Where a service has a config file, the envstack CLI shall draft its config block, pointing the addresses it can match at this run's ports, and list the ones it can't.
- **REQ-4** init shall never overwrite an existing stack file unless given --force.
- **REQ-5** When init writes a draft, the envstack CLI shall lint it and report the result.
- **REQ-6** When lint runs, the envstack CLI shall report compose dependencies with no healthcheck, services with no ready check, components no surface reaches and values that look like secrets, each with a fix, and exit 2 on warnings only with --strict.
- **REQ-7** guide shall print the loop and its rules in under 30 lines.
- **REQ-8** schema stack and schema report shall print the published JSON Schemas.
- **REQ-9** mcp shall serve the commands as tools over stdio, answering with the same JSON as --json, so an agent can bring a stack up, read its report and take it down.

## Scenarios

### SC-1 init drafts a stack file from a compose file

Covers: REQ-1, REQ-3

- When I run envstack init --dry-run --json on a repo with a compose file
- Then the draft runs the repo's API on the host with its environment pointing at the stack's ports
- And it waits for the one-shot migration and points the config file's database address at this run
- And it lists the dependency with no healthcheck, the program that doesn't listen and the address it couldn't match

### SC-2 With no compose file init defines the dependencies itself

Covers: REQ-2

- When I run envstack init --dry-run --json on a repo with no compose file
- Then the stack file has Postgres and Redis presets and no compose key
- And the compose file Envstack writes from it has a healthcheck for each
- And the stack file points the code's variables at them

### SC-3 init writes, lints and never overwrites

Covers: REQ-4, REQ-5

- Given a copy of the repo with a compose file
- When I run envstack init --json in it
- Then it writes envstack.yaml and lint finds no errors in it
- When I run envstack init again
- Then it exits 2, says the file exists and leaves it as it was

### SC-4 lint names what will likely break

Covers: REQ-6

- When I run envstack lint --json on a stack file with four problems
- Then it exits 0 and lists each warning with its rule, line and fix
- When I run envstack lint --strict
- Then it exits 2

### SC-5 guide and schema explain the loop and the files

Covers: REQ-7, REQ-8

- When I run envstack guide
- Then it prints the loop in under 30 lines
- When I run envstack schema stack and envstack schema report
- Then each prints its published JSON Schema

### SC-6 An MCP session brings a stack up and reads its report

Covers: REQ-9

- When an agent calls up, health and down through envstack mcp
- Then up answers with a healthy report, health reads the same stack, and down stops its service

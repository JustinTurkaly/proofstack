# Explain

`proofstack explain` and `envstack explain` list everything each tool can do, grouped by area, each with the command that does it. The plugin's explain skill runs both. This plan runs the built CLIs from the repo root.

## Requirements

- **REQ-1** When a user runs proofstack explain, the proofstack CLI shall list every capability grouped by area, each with a usage line and a one-line description.
- **REQ-2** When a user runs envstack explain, the envstack CLI shall list every capability grouped by area, each with a usage line and a one-line description.
- **REQ-3** When explain runs with --json, the CLI shall print one JSON document with the count, the areas, and each capability's command, usage, description and MCP tool where it has one.
- **REQ-4** When explain is given a topic, the CLI shall keep only the capabilities that match the start of a word, and exit 2 with a fix when nothing matches.
- **REQ-5** The listing shall come from one registry per CLI that a unit test checks against every dispatched command and MCP tool.
- **REQ-6** The Claude Code plugin shall have an explain skill that runs proofstack explain and envstack explain.
- **REQ-7** When an agent calls the explain tool on either MCP server, the server shall answer with the same JSON as explain --json.

## Scenarios

### SC-1 Proofstack lists what it can do

Covers: REQ-1, REQ-3

- When I run proofstack explain --json
- Then it names the tool, the count and the first area, with a usage line for each capability
- And the count is the number of capabilities, none is blank, and lock check names its MCP tool
- When I run proofstack explain as text
- Then each area shows with its capabilities under it

### SC-2 Envstack lists what it can do

Covers: REQ-2, REQ-3

- When I run envstack explain --json
- Then it names the tool and data load names its MCP tool
- When I run envstack explain as text
- Then the Data area shows with up's native driver

### SC-3 A topic narrows the list

Covers: REQ-4

- When I run proofstack explain replay --json
- Then every capability it keeps is about replay
- When I run proofstack explain lock --json
- Then it keeps lock approve and lock check but not the run line that mentions a requires block
- When I run envstack explain with a topic nothing matches
- Then it exits 2 with a fix

### SC-4 The list can't drift from the commands

Covers: REQ-5

- When I run the explain unit tests for both CLIs
- Then they pass

### SC-5 The skill and the MCP tool

Covers: REQ-6, REQ-7

- When I read the explain skill
- Then it is named explain, may run proofstack and envstack, and runs both explain commands
- When I call the explain tool on envstack mcp with a topic
- Then it answers with the narrowed count

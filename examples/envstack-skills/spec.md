# Envstack skills in the Claude Code plugin

The repo's Claude Code plugin gets three thin skills for Envstack: stack-up starts the stack and proves it healthy before any test, stack-debug finds and fixes the cause when a part fails and stops after a cap, and stack-data drafts factories, builds datasets and lints them. The skills only call envstack commands, so what they do is what the CLI does. This plan reads the plugin and the skills, checks every command they name against the CLI, and runs the first commands stack-up names on a small stack file.

## Requirements

- **REQ-1** The Claude Code plugin shall ship the stack-up, stack-debug and stack-data skills beside the Proofstack skills, each with a name and a description.
- **REQ-2** The stack-up skill shall bring the stack up and confirm every part and surface is healthy before any test runs.
- **REQ-3** When a check fails, the stack-debug skill shall read the report and the failing part's logs, fix the cause in the code, the compose file or the stack file, and try again, stopping after a set number of tries with a summary of what it tried.
- **REQ-4** The stack-data skill shall draft factories with data infer, build the datasets a set of requirements needs, and run data lint before it finishes.
- **REQ-5** The stack skills shall call only envstack commands, and only commands and flags the envstack CLI has.

## Scenarios

### SC-1 The plugin ships the stack skills

Covers: REQ-1

- When I read the plugin's skills folder and its plugin file
- Then the stack-up, stack-debug and stack-data skills are there beside the five Proofstack skills, each named after its folder
- And the plugin file names the stack skills

### SC-2 The skills call only envstack commands the CLI has

Covers: REQ-5

- When I run the plugin skills tests
- Then every command in the stack skills, in code blocks and inline, is an envstack command with flags the CLI has, and none is chained, piped or redirected
- And the Proofstack skills still pass their own check

### SC-3 stack-up proves the stack healthy before tests

Covers: REQ-2

- When I read the stack-up skill
- Then it checks the machine and the stack file, starts the stack, reads each part's state and each surface's checks, and refuses to test an unhealthy stack
- When I run the first commands it names on a small stack file
- Then doctor and the dry run answer in JSON and name the stack

### SC-4 stack-debug fixes the cause and stops at a cap

Covers: REQ-3

- When I read the stack-debug skill
- Then it reads the report and the part's logs, fixes the cause where it lives, and stops after 5 tries with what it tried

### SC-5 stack-data drafts, builds and lints

Covers: REQ-4

- When I read the stack-data skill
- Then it drafts factories with data infer, builds datasets from the requirements, lints the factories and loads every dataset again before it finishes

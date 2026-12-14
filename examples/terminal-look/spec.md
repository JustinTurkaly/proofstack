# Color and spinners in the terminal, plain everywhere else

Both command line tools color their output and show a spinner while they wait, but only for a person at a terminal. Agents, pipes and CI get the same plain text and JSON as before. This plan tests that with `proofstack` and `envstack` themselves.

## Requirements

- **REQ-1** When output goes to a pipe or a file, the CLIs shall print plain text with no color codes.
- **REQ-2** When FORCE_COLOR is set, the CLIs shall color their output as at a terminal.
- **REQ-3** When NO_COLOR is set, the CLIs shall print plain text, even with FORCE_COLOR set.
- **REQ-4** When --json is given, the CLIs shall print the same JSON document with no color codes, even with FORCE_COLOR set.
- **REQ-5** When a command fails at a terminal, the CLIs shall mark the error and its fix, and keep the plain "tool: message" and "  fix:" lines everywhere else.

## Scenarios

### SC-1 Piped output stays plain

Covers: REQ-1

- When I read the example spec through a pipe
- Then the output has the requirement IDs and no color codes

### SC-2 FORCE_COLOR colors the output

Covers: REQ-2

- When I read the example spec with FORCE_COLOR set
- Then the requirement IDs come out in the theme's purple

### SC-3 NO_COLOR wins

Covers: REQ-3

- When I read the example spec with both NO_COLOR and FORCE_COLOR set
- Then the output has no color codes

### SC-4 JSON never changes

Covers: REQ-4

- When I read the example spec as JSON with FORCE_COLOR set
- Then the JSON has the spec's title and no color codes

### SC-5 Errors are marked at a terminal and plain elsewhere

Covers: REQ-5

- When I run an unknown proofstack command through a pipe
- Then stderr starts with "proofstack:" and has a fix line
- When I run an unknown envstack command with FORCE_COLOR set
- Then stderr has the red cross and the fix line

# Envstack command line skeleton

The `envstack` command answers the way agents need before it starts anything: one JSON document with `--json`, errors with a fix, documented exit codes, and its version with the schema versions. This plan runs `envstack` through Proofstack's cli steps.

## Requirements

- **REQ-1** When any command runs with --json, the envstack CLI shall print exactly one JSON document on stdout and send logs to stderr.
- **REQ-2** If a command fails, then the envstack CLI shall print an error document with a code, a message and a fix, and exit with the documented code.
- **REQ-3** When the version command runs, the envstack CLI shall print its version and the stack and report schema versions.
- **REQ-4** When the schema command runs, the envstack CLI shall print the named JSON Schema for the stack file or the health report.

## Scenarios

### SC-1 The version answers in one JSON document

Covers: REQ-1, REQ-3

- When I run envstack version --json
- Then it exits 0 with the stack and report schema versions and nothing on stderr
- When I count the JSON documents it prints
- Then there is exactly one

### SC-2 Failures come back as error JSON with a fix

Covers: REQ-1, REQ-2

- When I run a command that isn't built yet
- Then it exits 2 and the error names the milestone that brings it, with a fix
- When I run an unknown command
- Then it exits 2 with one error document whose fix points at envstack help, and nothing on stderr

### SC-3 The schemas print

Covers: REQ-4

- When I ask for the stack file schema
- Then it exits 0 with a JSON Schema titled Envstack stack file
- When I ask for a schema that doesn't exist
- Then it exits 2 with a fix that lists the schemas there are

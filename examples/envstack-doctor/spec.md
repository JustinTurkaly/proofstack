# Envstack doctor

`envstack doctor` checks that a machine can run a repo's stack and its Proofstack plans before anyone runs `envstack up`. It starts nothing and changes nothing. This plan runs it against a small stack file that needs one secret from the environment.

## Requirements

- **REQ-1** When doctor runs in a repo with a stack file, the envstack CLI shall check the stack file, Go, Docker and Compose, git, Hurl, curl, jq, Node, Proofstack, the env vars the stack file needs and its fixed ports, and print a pass, warn or fail with a fix for each.
- **REQ-2** If something envstack up needs is missing, then doctor shall exit 1 and name it with a fix.
- **REQ-3** If an env reference with no default is unset, then doctor shall fail and name the variable, leaving out references that have a default.
- **REQ-4** When doctor runs where there is no stack file, the envstack CLI shall check only the tools, warn instead of failing, and exit 0.
- **REQ-5** When doctor runs with --json, the envstack CLI shall print one JSON document with each check's id, status, detail and fix, and the counts.

## Scenarios

### SC-1 Every check comes back in one JSON document

Covers: REQ-1, REQ-5

- Given the secret the stack file needs is set
- When I run envstack doctor --json on the stack file
- Then it names the stack and lists every check in order, each with a status
- And the env vars check passes and names the secret

### SC-2 A missing secret fails with its name and a fix

Covers: REQ-2, REQ-3

- Given the secret the stack file needs is not set
- When I run envstack doctor --json on the stack file
- Then it exits 1 and the env vars check fails naming the secret but not the variable with a default
- When I run envstack doctor without --json
- Then the text marks env vars FAIL and gives the fix

### SC-3 With no stack file only the tools are checked

Covers: REQ-4

- When I run envstack doctor in a folder with no stack file
- Then the stack file check warns, no check fails, and it exits 0

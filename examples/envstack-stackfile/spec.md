# Envstack reads, checks and plans a stack file

`envstack.yaml` sits beside the repo's compose file. Before anything starts, `envstack up --dry-run` reads both files, reports every problem with its line, resolves each `${...}` reference and works out the start order. This plan runs `envstack` through Proofstack's cli steps against small stack files in this repo.

## Requirements

- **REQ-1** When a stack file is read, the envstack CLI shall validate it and report every problem with its file and line number.
- **REQ-2** If a dependency in the stack file is not a service in the named compose file, then the envstack CLI shall stop with exit code 2 and name the dependency.
- **REQ-3** If a reference names a component that doesn't exist, then the envstack CLI shall stop with exit code 2 and name the reference.
- **REQ-4** The envstack CLI shall start each service after everything in its needs, with the dependencies first.
- **REQ-5** If needs form a cycle, then the envstack CLI shall stop with exit code 2 and print the cycle.
- **REQ-6** When up --dry-run runs, the envstack CLI shall print the resolved plan with secret values masked, without starting anything or writing to the compose file.

## Scenarios

### SC-1 A dry run prints the resolved plan

Covers: REQ-4, REQ-6

- When I run envstack up --dry-run --json on the example stack file
- Then it exits 0 with web starting on step 2 after console, references resolved and no password or token in the output
- When I hash the compose file before and after a dry run
- Then the hashes match

### SC-2 A dependency missing from the compose file stops the plan

Covers: REQ-1, REQ-2

- When I plan a stack file whose redis dependency isn't in compose.yaml
- Then it exits 2 with a problem on line 7 naming compose.yaml and a fix

### SC-3 Unknown references and cycles stop the plan

Covers: REQ-1, REQ-3, REQ-5

- When I plan a stack file whose service uses ${queue.url}
- Then it exits 2 and the problem names ${queue.url} on line 7
- When I plan a stack file where api and worker need each other
- Then it exits 2 and prints the cycle api → worker → api

# Envstack without Docker

Most agent sandboxes have no Docker daemon. The native driver runs a stack's dependencies as local processes instead, from a `native:` block on each dependency that says how to run it, where its data goes and how to tell it is ready. This plan runs a small stack, a file server, a one-shot job that reads from it and a service that needs both, with the native driver, then a stack whose file server crashes.

## Requirements

- **REQ-1** When up runs with the native driver, the envstack CLI shall start each dependency as a local process from its native block, with its data in .envstack/INSTANCE/data and its log in .envstack/INSTANCE/logs.
- **REQ-2** The envstack CLI shall record every process it starts as soon as it starts it, so that down stops all of them and frees their ports after the CLI that started them has exited.
- **REQ-3** If a native dependency exits while the stack is up, then status and health shall show it as failed with its exit code and last log lines.
- **REQ-4** When a native block has setup commands, the envstack CLI shall run them after the process starts and before the stack counts as ready.
- **REQ-5** When up runs with --driver auto, the envstack CLI shall pick docker when a Docker daemon answers and native when none answers and every dependency has a native block.
- **REQ-6** When up picks a driver, the envstack CLI shall say in its report which driver it picked and why.
- **REQ-7** If --driver native is asked for and a dependency has no native block, then up shall exit 2 and name the dependency.

## Scenarios

### SC-1 Auto picks native without a Docker daemon and docker with one

Covers: REQ-5, REQ-6

- Given no Docker daemon answers
- When I run envstack up --dry-run --json on the native example
- Then the driver is native, with the reason
- Given a docker command that answers
- When I run envstack up --dry-run --json again
- Then the driver is docker, with the reason

### SC-2 The stack runs as local processes and stops cleanly

Covers: REQ-1, REQ-2, REQ-4

- When I run envstack up --json --driver native on the native example
- Then the stack is healthy, the file server is healthy, the one-shot job completed with exit code 0 and the report names the native driver
- And the file the setup command wrote is served
- And status says the stack is running and logs show the file server's own log
- When I run envstack down --json
- Then it names the file server among the stopped dependencies, removes the data folder and nothing listens on its port

### SC-3 A crashed dependency shows its exit code and last log lines

Covers: REQ-3

- Given a stack whose file server serves for three seconds and then exits with code 7
- When I run envstack up with the native driver and wait for the crash
- Then status and health show the file server failed with exit code 7 and its last log line

### SC-4 A dependency with no native block is refused

Covers: REQ-7

- When I run envstack up --driver native on a stack where one dependency has no native block
- Then it exits 2 and names that dependency

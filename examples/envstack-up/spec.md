# Envstack starts, checks and stops a stack

`envstack up` makes sure Docker answers, starts the stack's Compose dependencies, builds and runs its Go services on the host, waits for each one to be ready and checks every surface. It writes one report and says exactly what failed and how to fix it. `envstack status`, `envstack logs` and `envstack down` work on the instance it started, even from a new shell. This plan runs `envstack` through Proofstack's cli steps against a small stack in this repo: Redis, a one-shot seed job that writes a greeting, and a Go service that reads it back.

## Requirements

- **REQ-1** When up runs and the stack has Compose dependencies, the envstack CLI shall make sure the Docker daemon answers and record its version in the report.
- **REQ-2** If docker or its compose plugin is not installed, then the envstack CLI shall stop with exit code 3 and say how to install it.
- **REQ-3** When up runs, the envstack CLI shall start the Compose dependencies under the instance's own project, wait for each to be healthy, and treat a one-shot dependency as ready when it exits 0.
- **REQ-4** When the dependencies are ready, the envstack CLI shall build each Go service once, start it with its resolved environment, log it to a file in the instance folder and wait for its ready check.
- **REQ-5** When every part is ready, the envstack CLI shall check each surface and exit 0 with a healthy report.
- **REQ-6** If a part fails, then the envstack CLI shall exit 1 with that part's check, expected and actual result, log tail and fix, and mark the parts that need it as blocked.
- **REQ-7** When status or logs runs on an instance that is up, the envstack CLI shall report what is running and print the named part's log.
- **REQ-8** When down runs, the envstack CLI shall stop the host services it started, remove the instance's Compose project and clear its state.

## Scenarios

### SC-1 Up starts the hello stack and every surface passes

Covers: REQ-1, REQ-3, REQ-4, REQ-5

- When I run envstack up --json on the hello stack as instance proof
- Then it exits 0 with Docker's version, Redis healthy, the seed job completed with exit 0, hello healthy and both api checks passed
- When I read the greeting from the base_url that up wrote to vars.env
- Then hello answers with the greeting the seed job stored in Redis

### SC-2 Status and logs read the running instance

Covers: REQ-7

- When I run envstack status --json for instance proof
- Then it says the instance is running with redis, seed and hello
- When I run envstack logs seed and envstack logs hello
- Then the seed log shows Redis said OK and the hello log shows where it listens

### SC-3 Down stops everything it started

Covers: REQ-8

- When I run envstack down --json for instance proof
- Then it exits 0, names hello as stopped and says the Compose project was removed
- When I ask Docker for the project's containers
- Then there are none, and status says the instance is not running

### SC-4 A service that crashes before it is ready

Covers: REQ-6

- When I run envstack up --json on a stack whose broken service exits 3
- Then it exits 1 with broken failed, its exit code, the error from its log and a fix, and web not started because it needs broken

### SC-5 A seed job that fails

Covers: REQ-3, REQ-6

- When I run envstack up --json on a stack whose seed job exits 4
- Then it exits 1 with seed failed, the line it printed, and app not started because it needs seed
- When I run envstack down on that stack
- Then it exits 0

### SC-6 Docker is not installed

Covers: REQ-2

- When I run envstack up --json with no docker on PATH
- Then it exits 3 with an error that names docker and says how to install it

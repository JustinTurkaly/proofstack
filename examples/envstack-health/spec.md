# Envstack checks readiness and surfaces

`envstack up` checks a stack in three layers: is each part running, is it ready, and do the surfaces answer. A ready check can send any method to a path and want a given status and body text, and it is tried again until its timeout. A surface check can be an http request, tried again for a few seconds, or a Hurl file run against the surface's address. Every failed check says what it expected and what its last try saw. This plan runs `envstack` through Proofstack's cli steps against a small Go service in this repo that takes a second to be ready.

## Requirements

- **REQ-1** When up runs, the envstack CLI shall report whether each service is ready and each surface check passed, with how long the dependencies, the services and the surfaces took.
- **REQ-2** When a service is started, the envstack CLI shall wait for its ready check to pass before it starts the services that need it.
- **REQ-3** When a ready check is http, the envstack CLI shall send its method to its path and try again every interval until the expected status and body text come back or its timeout runs out.
- **REQ-4** When a surface has a Hurl check, the envstack CLI shall run that Hurl file with base_url set to the surface's address.
- **REQ-5** If a check fails, then the envstack CLI shall report what the check expected and what its last try saw.
- **REQ-6** If a surface check fails, then the envstack CLI shall exit 1 with a report that is not healthy and a fix for that surface.

## Scenarios

### SC-1 Every layer is checked, with its timings

Covers: REQ-1, REQ-2, REQ-3, REQ-4

- When I run envstack up --json on the probe stack as instance proof
- Then it exits 0 with api ready after its one second warm-up, the worker that needs it healthy, the http and Hurl surface checks passed, and a time for each layer
- When I run envstack down for instance proof
- Then it exits 0

### SC-2 A surface that fails on purpose

Covers: REQ-5, REQ-6

- When I run envstack up --json on a stack whose api answers 500 on /status
- Then it exits 1 with api healthy, the http check expecting 200 and seeing 500, the Hurl check failed and a fix naming the check
- When I run envstack down for that instance
- Then it exits 0

### SC-3 A ready check that never passes

Covers: REQ-2, REQ-3, REQ-5

- When I run envstack up --json on a stack whose ready check wants a body that never comes
- Then it exits 1 with api failed, the body it wanted and the body its last try saw, and the worker not started because it needs api
- When I run envstack down for that instance
- Then it exits 0

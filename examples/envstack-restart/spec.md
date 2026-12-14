# Envstack rechecks and restarts a running stack

`envstack health` checks every part and surface of an instance that is up again, restarts nothing, saves the report and exits 1 when anything fails. `envstack restart NAME` stops one host service, builds it, starts it on the same port and checks it and every surface. This plan runs both through Proofstack's cli steps against the probe stack from examples/envstack-health.

## Requirements

- **REQ-1** When up or health runs, the envstack CLI shall save the report as report.json in the instance's folder.
- **REQ-2** When health runs, the envstack CLI shall check every dependency, service and surface of the instance again without restarting any of them.
- **REQ-3** If a service has stopped, then health shall exit 1 with that service failed, its log tail and a fix that names envstack restart.
- **REQ-4** When restart NAME runs, the envstack CLI shall stop that host service, build it, start it on the same port, then check it and every surface.
- **REQ-5** If a port a service needs is in use, then the envstack CLI shall report the service failed with that port and a fix.
- **REQ-6** If a surface answers 500, then health shall exit 1 with that check's expected and actual status.

## Scenarios

### SC-1 Health rechecks a healthy stack and saves the report

Covers: REQ-1, REQ-2

- When I start the probe stack and run envstack health --json on it
- Then it exits 0 with both services and the surface healthy
- When I read the instance's report.json and api's log
- Then the report is the healthy one, and api's log shows it started only once

### SC-2 Health finds a stopped service and restart brings it back

Covers: REQ-3, REQ-4

- When I stop the worker's process and run envstack health --json
- Then it exits 1 with the worker failed, its log tail and a fix naming envstack restart worker
- When I run envstack restart worker and then envstack restart api
- Then each exits 0 with that service healthy again and the surface passing

### SC-3 A port that is already in use

Covers: REQ-5

- When one instance of a stack with a fixed port is up and I start a second one
- Then the second exits 1 with api failed on port 18431 being in use and a fix that says how to find what holds it
- When I stop both instances
- Then each exits 0

### SC-4 Health reports a surface that answers 500

Covers: REQ-1, REQ-6

- When I start the stack whose api answers 500 and run envstack health --json on it
- Then it exits 1 with api healthy and the surface check expecting 200 and seeing 500
- When I stop that instance
- Then it exits 0

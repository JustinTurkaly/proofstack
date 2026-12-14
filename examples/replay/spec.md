# Step through the Go code a request ran

A run can record, through Delve, the Go code that each request ran in a service. The evidence page and `proofstack replay show` then step through it line by line, with the values at each step. This plan tests that on a small order service, `examples/replaydemo`, running under Delve.

## Requirements

- **REQ-1** When a run is given `--replay SERVICE=ADDR` for a service running under Delve, the run shall record the code each request ran in that service: the function, file and line of each step, and the values in scope.
- **REQ-2** When a recorded request matches a plan step by its Proofstack-Step header, or by its method and path in plan order, the Run IR shall link the step to its recording, leaving out health checks.
- **REQ-3** When `proofstack replay show DIR STEP` runs, the CLI shall print the code that step ran, as JSON with the service, step, request and stops when `--json` is given.
- **REQ-4** The recording shall mask secret values, in values and in source lines, so that it never holds the value of a secret variable.
- **REQ-5** When a run has recordings, the evidence page shall show a Replay button on each linked step that steps through the code with Back, Next and Step out, showing the current line and the values.
- **REQ-6** If `--replay` names an address that isn't on this machine, then the run shall refuse it with exit code 2.
- **REQ-7** When the run ends, the recording shall stop and leave the service running.
- **REQ-8** The run shall record nothing unless `--replay` is given.

## Scenarios

### SC-1 Record a run with replay

Covers: REQ-1, REQ-2, REQ-7

- Given the demo service runs under Delve
- When I run the demo plan with --replay
- Then the run passes and keeps a replay file
- And both files are valid
- And three steps link to a recording and the health check doesn't
- And the service still answers

### SC-2 Read a step's code from the command line

Covers: REQ-3

- When I ask for the code the order step ran, as JSON
- Then I get the service, the step, the request and its stops, down into the sort callback
- When I ask for the code the rejected order ran, as text
- Then I see the validate function and the item it rejected

### SC-3 Secrets stay out of the recording

Covers: REQ-4

- When I search the run, the replay and the evidence page for the token
- Then it isn't there
- And the token variable shows as masked

### SC-4 The evidence page carries the replay

Covers: REQ-5

- When I look at the evidence page
- Then the order step has a replay pane and the page holds the recording

### SC-5 Off by default, and only on this machine

Covers: REQ-6, REQ-8

- When I ask to record a service on another machine
- Then the run is refused with exit code 2, naming loopback
- When I run the demo plan without --replay
- Then nothing is recorded

### SC-6 Step through a request on the evidence page

Covers: REQ-5

- Given the evidence page from SC-1 is served
- When I open the order step and press Replay
- Then I see the first step of the code with its line marked
- When I press Next twice
- Then the masked token shows as a new value
- When I step forward into the validate call and press Step out
- Then I am back in createOrder on the line that called it

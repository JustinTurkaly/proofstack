# Run cli steps in the curl back end

Plan IR has a `cli` step kind, and the curl back end runs it, so a plan can test a command line tool. This plan tests `proofstack` itself that way.

## Requirements

- **REQ-1** When a plan has a cli step, the curl back end shall write it into the scenario's script so that reading the script back gives the same step.
- **REQ-2** When a cli step runs, the runtime shall run the command with its arguments, extra environment and folder, with variables filled in, and record its exit code, stdout, stderr and duration.
- **REQ-3** When a cli step has checks, the runtime shall check exit_code, stdout, stderr and duration, reading stdout as JSON for a json check.
- **REQ-4** When a cli step captures a value, the runtime shall capture from exit_code, stdout, stderr or json, for later steps to use.
- **REQ-5** When a cli step runs, the Run IR and the evidence page shall show its exit code, stdout and stderr, masked like a response body.
- **REQ-6** The conformance suite shall confirm the curl back end's cli claims with its command line scenario.

## Scenarios

### SC-1 The CLI answers in JSON

Covers: REQ-2, REQ-3, REQ-4

- When I run proofstack version --json
- Then it exits 0 with the schema versions on stdout and nothing on stderr
- When I run an unknown command with a captured word in an environment variable
- Then it exits 2 with error JSON that has a fix
- When I run proofstack status in the example's own folder
- Then it reports a stage

### SC-2 A fixture plan round trips and its run shows the output

Covers: REQ-1, REQ-2, REQ-5

- When I emit the fixture plan to curl and read it back
- Then the plan comes back the same
- When I run the fixture with a secret token
- Then the Run IR holds the exit code and the masked stdout, and the evidence page shows the output

### SC-3 The conformance suite confirms the cli claims

Covers: REQ-6

- When I run the conformance suite for curl
- Then it passes and confirms kind cli and the exit_code, stdout and stderr subjects and captures

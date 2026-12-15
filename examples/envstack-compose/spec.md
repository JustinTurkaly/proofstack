# Envstack generated compose file

A repo with no compose file can still use Envstack: the stack file names each dependency by preset (postgres, redis, pulsar, aerospike, wiremock) or by image, and Envstack writes `compose.envstack.yaml` from it. `envstack up` writes it before starting; `envstack compose show`, `write` and `eject` work with it directly. This plan runs them on a copy of a small stack file, so nothing needs Docker.

## Requirements

- **REQ-1** When compose show runs on a stack file with no compose file, the envstack CLI shall print the compose file it would write, with an image, a healthcheck and a data volume for each preset, and a header that hashes the stack file and the body.
- **REQ-2** When compose write runs, the envstack CLI shall write compose.envstack.yaml when it is missing or from an older stack file, and leave it unchanged when it already matches.
- **REQ-3** If compose.envstack.yaml was changed by hand, then the envstack CLI shall refuse to write over it, exit 2 and say how to keep the edits.
- **REQ-4** When compose eject runs, the envstack CLI shall drop the header from the compose file, name it in the stack file with compose: and move each dependency's container settings into it, so the repo owns the file.
- **REQ-5** If the stack file names its own compose file, then compose show shall exit 2 and say that nothing is generated.

## Scenarios

### SC-1 Show prints the generated file

Covers: REQ-1

- Given a stack file with a postgres preset, a redis preset and a WireMock image
- When I run envstack compose show --json
- Then the content has each image, the postgres healthcheck, the data volumes and both hash lines

### SC-2 Write is safe to run again and never overwrites an edit

Covers: REQ-2, REQ-3

- When I run envstack compose write twice
- Then the first says written and the second says unchanged
- When I edit the file by hand and run envstack compose write
- Then it exits 2, keeps the edit and points at compose eject

### SC-3 Eject hands the file to the repo

Covers: REQ-4, REQ-5

- When I run envstack compose eject
- Then the stack file names compose.envstack.yaml and its dependencies carry no container settings
- And the compose file has no hash header
- When I run envstack compose show again
- Then it exits 2 because the stack names its own compose file

# Envstack hands a healthy stack to Proofstack

`envstack exec -- CMD` runs a command with a healthy instance's outputs in its environment, as `PROOFSTACK_VAR_<name>`, and with the stack file's pinned tools first on its PATH. So a plan runs locally with the same Hurl as CI, on a machine with no Hurl installed. `envstack env` prints the same outputs for a shell, and `envstack tools` fetches the pinned tools into a cache every repo on the machine shares. This plan runs `envstack` through Proofstack's cli steps against the hello stack from the `envstack up` example, which pins Hurl 8.0.1.

## Requirements

- **REQ-1** When the stack is healthy, the envstack CLI shall write the stack file's outputs to `.envstack/<instance>/vars.env` in the format `proofstack run --vars` reads.
- **REQ-2** When env runs, the envstack CLI shall print the outputs as dotenv, JSON or shell exports.
- **REQ-3** Where the stack file pins tools, the envstack CLI shall fetch each one, check it against its pinned checksum and keep it in the shared cache.
- **REQ-4** When exec -- CMD runs, the envstack CLI shall run CMD with the outputs in its environment and the pinned tools first on its PATH, and exit with CMD's exit code.
- **REQ-5** If the version of a pinned tool found on the PATH differs from the pin, then the envstack CLI shall use the pinned one and say which versions it saw.
- **REQ-6** If the stack isn't healthy when exec runs, then the envstack CLI shall stop with exit code 1 and point to up.

## Scenarios

### SC-1 Exec brings the pinned Hurl to a machine with none

Covers: REQ-3, REQ-4

- Given no hurl on this machine's PATH
- When I run envstack up on the hello stack as instance exec and then envstack tools
- Then the stack is healthy and tools lists hurl 8.0.1 from the cache
- When I run hurl --version through envstack exec
- Then it answers with 8.0.1

### SC-2 The outputs reach Proofstack and shells

Covers: REQ-1, REQ-2

- When I read the instance's vars.env
- Then it holds base_url and redis_url
- When I run envstack env as JSON and as shell exports
- Then both give base_url

### SC-3 A Hurl plan runs green through exec

Covers: REQ-4

- When I run proofstack run on a Hurl plan through envstack exec
- Then the plan reads base_url from the outputs and passes with the pinned Hurl

### SC-4 A different Hurl on the PATH is passed over

Covers: REQ-5

- Given a hurl 7.0.0 first on the PATH
- When I run hurl --version through envstack exec
- Then the pinned 8.0.1 answers and envstack says it passed over 7.0.0

### SC-5 Exec stops when the stack isn't up

Covers: REQ-6

- When I take the instance down and run envstack exec
- Then it exits 1 and points to envstack up

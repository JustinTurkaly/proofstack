# Envstack starts the environment a profile or a plan needs

`envstack up` starts every part by default. With `--profile` or `--requires` it starts only what the services under test need: each service under test runs real, Envstack follows its needs, and each part it reaches runs in the mode the profile asks for or a default. `envstack plan` prints that environment with a reason for each part and starts nothing, and `envstack profiles` lists the profiles. When an instance that is up is started again with another environment, Envstack stops the containers the new one doesn't need and starts the rest. This plan runs `envstack` through Proofstack's cli steps against the modes example's stack.

## Requirements

- **REQ-1** When up or plan is given --profile or --requires, the envstack CLI shall start only the environment that profile or requires block asks for.
- **REQ-2** When it works out an environment, the envstack CLI shall run each service under test real and add every part a real part needs, leaving out the rest.
- **REQ-3** When an environment names no mode for a part, the envstack CLI shall run a mock-only part as a mock, a service with a mock as a mock, and any other part real.
- **REQ-4** When an environment names no surfaces, the envstack CLI shall check the surfaces whose addresses point only at real parts.
- **REQ-5** When plan runs, the envstack CLI shall print each part with its kind, mode and reason, the parts left out and the surfaces, starting nothing.
- **REQ-6** When up starts an environment, the envstack CLI shall save it with the instance, so health and restart check that same environment.
- **REQ-7** When up starts an instance that is up with another environment, the envstack CLI shall stop the containers the new environment doesn't need and start the rest.
- **REQ-8** When profiles runs, the envstack CLI shall list each profile with the parts it starts and their modes.

## Scenarios

### SC-1 Profiles are listed with what they start

Covers: REQ-8

- When I run envstack profiles --json on the modes stack
- Then it exits 0 listing api-only with audit as a stub, and full with every part real but the platforms mock

### SC-2 Plan shows the environment and why, starting nothing

Covers: REQ-1, REQ-2, REQ-3, REQ-4, REQ-5

- When I run envstack plan --json with the api-only profile
- Then it exits 0 with the api under test, each part's mode and reason, web left out and only the api surface checked
- When I run envstack plan --json with a requires block that names only the api
- Then it exits 0 with the cache and audit real, the billing service and platforms as mocks, and the reason for each
- When I run envstack status for an instance named plan
- Then it says the instance isn't up, because plan started nothing

### SC-3 Switching an instance from one profile to another

Covers: REQ-1, REQ-6, REQ-7

- When I run envstack up --json with the api-only profile as instance switch
- Then it exits 0 with the billing mock healthy and no cache container
- When I run envstack up --json with the full profile on the same instance
- Then it exits 0 with the cache and billing real and healthy
- When I run envstack status --json and envstack health --json on it
- Then status lists the cache and the platforms mock but no billing mock, and health checks the full profile
- When I run envstack down for instance switch
- Then it exits 0

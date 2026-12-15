# Envstack recipes and fetched binaries

The native driver runs a stack without Docker, but each dependency needs a command that starts it. Recipes save writing one for well-known servers: `recipe: postgres` (or redis, pulsar, wiremock) is the whole native block. A recipe finds the server on the system, or fetches its official release once into a cache every repo shares, checked against a checksum pinned in envstack. This plan runs a stack with a Postgres database and a WireMock mock server from recipes and a Go service that needs both, twice, then shows a fetch with the wrong checksum and a missing tool being refused.

## Requirements

- **REQ-1** When a dependency's native block names a recipe, the envstack CLI shall run that server as a local process without a run command of the stack file's own.
- **REQ-2** When a recipe needs a release file that isn't in the shared cache, the envstack CLI shall fetch it once from the official release and check it against a checksum pinned in envstack before using it.
- **REQ-3** When up uses a recipe, the envstack CLI shall say in its report where each tool came from: the system, a fetch or the cache.
- **REQ-4** When a later up needs a release file that is already in the cache, the envstack CLI shall use the cached file without fetching it again.
- **REQ-5** When a Go service's source hasn't changed since its last build, the envstack CLI shall reuse that build instead of building it again.
- **REQ-6** If a fetched file doesn't match its pinned checksum, then up shall exit 3, delete the file and name both checksums.
- **REQ-7** If a recipe needs a tool that is missing and that Envstack can't fetch, then up shall exit 3 and give the command that installs it.

## Scenarios

### SC-1 The first up runs Postgres and WireMock from recipes

Covers: REQ-1, REQ-2, REQ-3

- Given an empty cache
- When I run envstack up --json --driver native on the recipes example
- Then the stack is healthy, Postgres and Java come from the system and the WireMock jar was fetched
- And the Go service reaches the database and gets pong from the mock server
- When I run envstack down
- Then it exits 0

### SC-2 The second up uses the cache and the earlier build

Covers: REQ-4, REQ-5

- When I run envstack up --json --driver native again with the same cache
- Then the stack is healthy and the WireMock jar comes from the cache
- And the Go service's build is reused because its source hasn't changed
- When I run envstack down
- Then it exits 0

### SC-3 A fetched file with the wrong checksum is refused

Covers: REQ-6

- Given a mirror folder whose WireMock jar is not the real one, and an empty cache
- When I run envstack up --driver native with that mirror
- Then it exits 3, names the pinned and the actual checksum and leaves no file in the cache

### SC-4 A missing tool is refused with the command that installs it

Covers: REQ-7

- Given no Java on the PATH and no JAVA_HOME
- When I run envstack up --driver native on the recipes example
- Then it exits 3 and gives the command that installs Java

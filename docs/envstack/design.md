# Design: Envstack, a running environment an agent can trust

Status: draft, Dec 14, 2026 (third pass: leans on Docker Compose, picked by Justin; plus profiles, modes and service config; every open choice decided by Justin on Dec 14). Planning only: nothing is built yet. Build tracked in the Linear project Proofstack, under the milestones that start with "Envstack".

Name: **Envstack**. It lives in the Proofstack repo as its own command, `envstack`, beside `proofstack`, with its code in its own folder. Proofstack still works on its own, without Docker.

## Why this exists

Proofstack (JustinTurkaly/proofstack) makes an agent prove its work: requirements become a test plan, the plan becomes Hurl and Playwright tests, and each run becomes an evidence page. Proofstack checks a system. It does not start one.

Today that gap is filled by hand. Ad Tracer, the first real system Proofstack tests, starts with `docker compose up` and a shell loop that polls four `/healthz` ports, and that only runs in CI. In the cloud sandbox where the agent writes the code, nobody started the Docker daemon, so Postgres, Pulsar and the services never ran there, and plan mistakes showed up only after a push (HONEY-181).

The daemon is there, though. Measured on Dec 14 in the same sandbox: `dockerd` starts as root, images pull through the sandbox's proxy, and Ad Tracer's `docker compose up --wait postgres pulsar pulsar-init` is healthy in about 15 seconds with images cached. Building images fails, because the proxy's certificate isn't trusted inside a build, but Ad Tracer's Go services build on the host in 30 seconds and all four answer `/healthz` within a second of starting. So the stack can run where the agent works. What is missing is the glue: start the daemon, bring up the dependencies, run the repo's own services, prove the whole thing is healthy, give it known data, and tell the agent plainly what broke.

Envstack is that glue. One small file in a repo, next to its compose file, says how the system fits together. One command brings it up wherever the agent is, waits until it is really ready, and answers with a short report: every part healthy, or which part is not and why. Proofstack verifies; Envstack gives it something running, with the right data in it, to verify against.

### Goals

- **One command to a healthy stack.** `envstack up` starts the dependencies with Compose, builds and runs the repo's Go services on the host, runs setup, and returns only when everything passes its checks, or fails with the reason.
- **Works wherever Docker can run.** Envstack starts the Docker daemon if it is installed but not running, handles a proxy certificate where one is in the way, and says exactly what to install where Docker is missing.
- **Health an agent can read.** Every part has a readiness check, and the system's surfaces (the UI, each public API) have their own checks on top. The answer is one JSON report with a `fix` hint on every failure, plus the log lines that explain it.
- **Seed data that composes.** Factories, traits and datasets make the data a test needs, consistent across Postgres, Aerospike, Redis, Pulsar and mocks, and reproducible from a seed.
- **Fast, clean resets.** Postgres template databases bring a loaded dataset back in about a tenth of a second, so every test can start from the same state.
- **Connection details for Proofstack's checks.** Envstack checks only health. Checking what a test wrote is Proofstack's job (HONEY-180), so Envstack hands it the connection details for every store it started, as vars.
- **Hands off cleanly to Proofstack.** Envstack writes the URLs, ports and dataset ids as a vars file that `proofstack run --vars` reads, and pins the tools a run needs, such as Hurl.
- **Only the environment a test needs.** A Proofstack plan names the services it tests; Envstack starts those for real, mocks or stubs what they call, leaves the rest off, and writes each service's config file to match.
- **Safe to run side by side.** Two agents in two worktrees can each run their own copy of the stack without port clashes.

### Non-goals (for v0.x)

- Our own builds of databases and brokers. Without Docker, the native driver (HONEY-193) runs each dependency from its `native:` block, and recipes (HONEY-194) run Postgres, Redis, Pulsar and WireMock from the system or from their official releases, fetched once and checked against pinned checksums. Envstack doesn't patch or repackage any of them.
- Checking what a test wrote. That is Proofstack's job, after the test; Envstack starts the environment, seeds it and hands over the connection details.
- Production or shared deployments, Kubernetes, Helm or Terraform.
- Heavy load generation, chaos testing and race scenarios. Those can come later on top of a stack Envstack started. Speed limits are in scope since HONEY-328, in Proofstack: a `speed` step measures one thing against a limit on the stack Envstack started. It isn't a load generator, and tools such as k6 do that better.

## How it works

```
 compose.yaml + envstack.yaml ─► plan ─► docker ready? ─► compose up --wait ─► setup ─► build + run services ─► surfaces ─► data ─► report
  (in the app repo)            order,   start dockerd,    dependencies,         topics,   on the host, in        the UI, each  default  JSON + vars
                               ports,   proxy CA          healthchecks          migrations needs order          public API    dataset  for Proofstack
                               instance
```

1. **Read** `envstack.yaml` and the compose file it points at, or write that compose file from the stack file when the repo has none (see The stack file), and check both against Envstack's schema.
2. **Plan** which parts run and in which mode (from a Proofstack plan, a profile, or the whole stack), the start order, give each instance its own Compose project name and ports, and resolve every `${...}` reference.
3. **Make sure Docker answers.** If the daemon is installed but not running, start it. If the sandbox has a proxy with its own certificate, make it available where a build or a container needs it.
4. **Start dependencies** with `docker compose up --wait` for the services the stack file lists, so Compose's own healthchecks decide when each is ready. One-shot dependencies (`wait: completed`) are started apart with `up --detach` and watched until they exit, because `up --wait` reports any exited container as a failure, even one that exited 0.
5. **Set up**: run setup steps once their dependency is ready (migrations, topics, namespaces). Most repos already do this in an init container, which Envstack simply waits for.
6. **Start the repo's services** on the host: build each Go service once, write its config file for this instance, run it with its resolved environment, and wait for its readiness check before starting what needs it.
7. **Check surfaces**: run the surface checks, the system-level proof that the parts work together.
8. **Load data**: load the default dataset if the stack file names one, and save it as the reset point.
9. **Report**: print the health report, write `.envstack/<instance>/report.json` and `.envstack/<instance>/vars.env`, and exit 0, or exit 1 with the failing part, its last log lines and a fix.

## Where things run

| Part | Runs in | Why |
|---|---|---|
| Databases, brokers, caches, mocks (Postgres, Pulsar, Aerospike, Redis, WireMock) | Docker, through the repo's compose file | Official images, real healthchecks, the same setup CI uses, and no Java or Linux-only server on the agent's machine. Aerospike's server runs only on Linux, so on a Mac it needs Docker anyway. |
| The repo's own Go services | Host processes, supervised by Envstack | Builds use the host's Go and module cache, take seconds, avoid the proxy certificate problem inside image builds, and restart in about a second after a code change. |
| The UI | Built once on the host, served by its Go service | Matches how Ad Tracer ships it. A dev server with hot reload can come later. |

**Docker bootstrap.** `envstack up` checks whether the daemon answers. If not and `dockerd` is installed and Envstack may start it (as root on Linux), it starts it, waits for it, and logs where. A `dockerd` that is still starting or shutting down holds its pid file, so Envstack waits for it to answer or exit before starting a new one. If Docker is missing, it stops with exit code 3 and the install command for that machine: Docker Engine on Linux, Docker Desktop, OrbStack or Colima on a Mac.

**Proxy certificate.** Pulls work through the sandbox proxy, but builds inside containers don't trust its certificate. Envstack avoids image builds for the repo's own services, and where a compose service must be built, it passes the proxy settings and the certificate bundle into the build. The report names this as the cause when a build fails with an unknown-authority error.

**Compose stays the source of truth for containers.** Envstack never rewrites the compose file. A person can still run `docker compose up` by hand; Envstack adds the host services, surfaces, data, report and vars on top.

## The stack file

Envstack supports two ways to describe a stack (decided by Justin on Dec 14: support either).

- **Layered on a compose file** (the default, and built first). The repo keeps its own compose file for databases, brokers and mocks, and `envstack.yaml` sits beside it and adds only what Compose lacks: the repo's own services, profiles and modes, config files, surfaces, seed data and outputs. Envstack reads the compose file but never changes it, so people who already run `docker compose up` keep doing so.
- **Generated compose file**, for a repo that has none. The stack file defines the dependencies itself and Envstack writes the compose file from it. See Generating the compose file, below.

The stack file says which way it works: a `compose:` key means layered (one file, or a list such as `[compose.yaml, compose.override.yaml]`, merged the way `docker compose -f` merges them); dependencies with `image:` or `preset:` and no `compose:` key mean generated. `lint` stops on a file that mixes the two.

Ad Tracer already has a compose file, so its stack file is layered and would look like this:

```yaml
version: 1
name: adtracer
compose: compose.yaml

dependencies:            # services in compose.yaml, started with `compose up --wait`
  postgres:
    url: postgres://postgres:adtracer@${host}:${port.5432}
  pulsar:
    url: pulsar://${host}:${port.6650}
    admin_url: http://${host}:${port.8080}
  pulsar-init: { wait: completed }       # one-shot setup container: wait until it exits 0

services:                # the repo's own code, built and run on the host
  platformsim:
    go: ./cmd/platformsim
    env: { ADDR: ":${port}" }
    ready: { http: /healthz }

  console:
    go: ./cmd/console
    needs: [postgres, pulsar-init]
    env:
      ADDR: ":${port}"
      DATABASE_URL: ${postgres.url}/console?sslmode=disable
      PULSAR_URL: ${pulsar.url}
      PULSAR_ADMIN_URL: ${pulsar.admin_url}
    ready: { http: /healthz }

  integration:
    go: ./cmd/integration
    needs: [postgres, pulsar-init, platformsim]
    env:
      ADDR: ":${port}"
      DATABASE_URL: ${postgres.url}/integration?sslmode=disable
      PULSAR_URL: ${pulsar.url}
      PLATFORMSIM_URL: ${platformsim.url}
    ready: { http: /healthz }

  web:
    go: ./cmd/web
    needs: [console]
    build_first: { dir: web/app, run: npm ci && npm run build }
    env:
      ADDR: ":${port}"
      CONSOLE_URL: ${console.url}
    ready: { http: /healthz }

surfaces:
  ui:
    url: ${web.url}
    checks:
      - http: GET /
        expect: { status: 200, body_contains: "<div id=\"root\">" }
  console-api:
    url: ${console.url}
    checks:
      - hurl: tests/smoke/console.hurl
  integration-api:
    url: ${integration.url}
    checks:
      - hurl: tests/smoke/integration.hurl

data:
  default: two_advertisers

outputs:
  base_url: ${web.url}
  console_url: ${console.url}
  integration_url: ${integration.url}
```

- **Dependencies** are compose service names. `${port.5432}` is the host port Compose published for container port 5432 in this instance, so the file works with fixed or random ports. A dependency is ready when Compose says it is healthy, or, with `wait: completed`, when a one-shot container has exited 0.
- **Services** are the repo's own programs: `go: PATH` builds that package; `command:` runs anything else. Each gets a free port as `${port}` unless one is fixed, and every service gets `url`, `host` and `port` that others can reference.
- **References** are `${host}`; `${port}` (a service's own port); `${port.N}` (a dependency's host port for container port N); `${NAME.url}`, `${NAME.host}` and `${NAME.port}` for a service; `${NAME.url}`, `${NAME.admin_url}`, `${NAME.host}` and `${NAME.port.N}` for a dependency; and `${env.NAME}` or `${env.NAME:-default}` for a variable from the environment. `$${` writes a literal `${`. A dependency's own url may use only `${host}`, `${port.N}` and `${env.NAME}`. `envstack up --dry-run` checks every reference, names any it can't resolve with its line, and prints the resolved plan with secret-looking values masked.
- **Surfaces** are what a person or a test uses from outside. Their checks are plain HTTP checks or Hurl files.
- **Outputs** and dataset outputs become the vars file Proofstack reads.

Ad Tracer's compose file already has healthchecks on every service and a `pulsar-init` container that creates the tenant, namespaces, retention and topics, so it needs no change. The services and ports above are Ad Tracer's real ones (console 8081, integration 8082, platformsim 8090 and web 8080 when fixed); the smoke Hurl files are illustrative. When Ad Tracer's platform mocks move to WireMock (HONEY-131), `platformsim` becomes a `platforms` dependency in the compose file, which is what the WireMock examples below assume.

A repo with no compose file can let `envstack init` draft the generated mode instead: its dependencies go into the stack file as presets or official images, and Envstack writes the compose file from it (see Generating the compose file, below).


### Generating the compose file

When a repo has no compose file, its dependencies go straight into `envstack.yaml`:

```yaml
version: 1
name: newapp

dependencies:
  postgres:
    preset: postgres                 # image, port, healthcheck and data volume filled in
    version: "16"
    env: { POSTGRES_PASSWORD: dev }
    url: postgres://postgres:dev@${host}:${port.5432}
  pulsar:
    preset: pulsar
    url: pulsar://${host}:${port.6650}
  billing-mock:
    image: wiremock/wiremock:3.9.1   # any image, with the usual Compose fields
    ports: [8080]
    healthcheck: { http: /__admin/health }
    volumes: ["./mocks/billing:/home/wiremock"]
```

- **Presets** for Postgres, Pulsar, Aerospike, Redis and WireMock fill in the official image, ports, a healthcheck and a data volume. Every field can be overridden. A preset is only a starting point for a Compose service, not a separate way to run the store, so the layered and generated modes run exactly the same way.
- **Any image** works with a subset of Compose's own fields: `image`, `env`, `ports`, `volumes`, `command`, `healthcheck`, `depends_on`.
- **The written file** is `compose.envstack.yaml` in the repo, with a header saying it was generated and a hash of the stack file it came from. `up` rewrites it when the stack file changes. If someone edited it by hand, `up` stops and says so rather than overwrite the edit. It is a normal compose file, so `docker compose -f compose.envstack.yaml up` works without Envstack.
- **Switching to layered.** `envstack compose eject` adds a `compose:` key pointing at the written file and removes the header, so the repo owns the compose file from then on.

## Profiles, modes and service config

A test rarely needs the whole system. A change to the integration service needs Postgres, Pulsar and something that answers like the ad platforms; it doesn't need the console or the UI. A change to the console needs the console's own database, but the integration service it calls can be a mock and the cache it never touches in that test can be a stub. Envstack starts exactly that, and writes each service's config file so it points at whatever is running. Nobody edits a config file by hand.

There are two ways to say what to start. A **Proofstack plan** says what it tests, and Envstack works out the rest. A **profile** in the stack file names a combination by hand, for work outside a plan. Both resolve to the same thing: a list of parts, each with a mode.

### Modes

Every part, a dependency or one of the repo's own services, runs in one of three modes:

| Mode | What runs | Use it when |
|---|---|---|
| `real` | The real thing: a Compose service for a dependency, the built Go program for a service. | The test exercises it. |
| `mock` | WireMock with a folder of recorded mappings, answering like the real HTTP API. Envstack adds it to the instance's Compose override file, so the repo's compose file stays untouched. | The test calls it and needs believable answers: an external ad API, or another internal service. |
| `stub` | The lightest thing that lets the caller start: a config switch that turns the client off, or a tiny listener Envstack runs that accepts connections (`tcp`) or answers 200 to everything and records the requests (`http`). | The code connects to it at startup but the test never uses it. |

The stack file says which modes each part supports. `real` is the default and needs no line:

```yaml
dependencies:
  postgres:  { url: "postgres://postgres:adtracer@${host}:${port.5432}" }
  pulsar:    { url: "pulsar://${host}:${port.6650}" }
  aerospike:
    url: "${host}:${port.3000}"
    stub: { set: { aerospike.enabled: false } }      # the client has an off switch; nothing starts
  platforms:                                         # the external ad APIs
    mock: { wiremock: mocks/platforms }              # mock is the only mode an external API gets

services:
  console:
    go: ./cmd/console
    needs: [postgres, pulsar, aerospike, integration]
    config: { file: config/local.yaml, pass: { env: CONFIG_FILE } }   # see below
  integration:
    go: ./cmd/integration
    needs: [postgres, pulsar, platforms]
    mock: { wiremock: mocks/integration }            # how integration looks when it isn't under test
    stub: { serve: http }
    config: { file: config/local.yaml, pass: { env: CONFIG_FILE } }
```

This example grows Ad Tracer with an Aerospike cache and config files to show the shape; today Ad Tracer has no Aerospike and its services read environment variables, which `env:` keeps covering.

A stub is a promise that the test doesn't use the part. The report and the evidence mark every stubbed and mocked part, and a `stub: { serve: tcp }` listener logs any bytes a client sends it, so a test that quietly starts using a stub shows up in the report as a warning with the caller's name.

### From a Proofstack plan

A plan already says what it tests. Its `requires` block names the services under test, any modes that differ from the defaults, and the dataset:

```yaml
# tests/e2e/HONEY-127/plan.yaml (Proofstack)
requires:
  stack: adtracer
  under_test: [console]
  modes: { integration: mock, aerospike: stub }
  dataset: two_advertisers
  surfaces: [console-api]
```

`proofstack run` hands that block to `envstack ensure`, which works out the rest from the stack file:

1. Everything in `under_test` runs `real`.
2. Everything they need, followed through `needs`, is added. A part named in `modes` gets that mode. Any other dependency runs `real`. Any other service runs in its `mock` mode if it has one, so the test stays about the services it names, and `real` otherwise.
3. A mocked or stubbed part's own needs are dropped: a mocked integration service needs no platforms mock.
4. Anything nobody needs doesn't start.

For the plan above, Envstack starts:

| Part | Mode | What runs |
|---|---|---|
| console | real | Built on the host, with a generated `local.yaml` |
| postgres | real | Compose service |
| pulsar | real | Compose service (and `pulsar-init`) |
| integration | mock | WireMock with `mocks/integration`, added through the override file |
| aerospike | stub | Nothing; `aerospike.enabled: false` in console's config |
| platforms, platformsim, web | — | Not needed, not started |

`envstack plan --requires plan.yaml` prints that table without starting anything, so an agent can see the environment before it waits for it. The resolved list is saved as `.envstack/<instance>/profile.json`, and the evidence page shows it.

A scenario inside a plan can override `modes` for itself, for example to run integration `real` for the one scenario that follows a draft all the way to the platforms. `proofstack run` groups scenarios by the environment they resolve to and calls `ensure` once per group, so a plan with one override brings the stack to two shapes, not one per scenario. An instance already in the right shape is reused as is.

### Profiles by hand

For running things outside a plan, the stack file can name the common shapes. A profile uses the same fields as a plan's `requires`:

```yaml
profiles:
  integration-only:
    under_test: [integration]
  console:
    under_test: [console]
    modes: { aerospike: stub }          # integration falls back to its mock
  console-and-integration:
    under_test: [console, integration]
    modes: { aerospike: stub }
  full:
    under_test: all
```

`envstack up --profile console` starts that shape, `envstack profiles` lists them with what each would start, and a plan can name a profile instead of spelling it out (`requires: { profile: console }`). `lint` refuses a profile whose services need something that can't start in the mode it asks for, for example a mock with no mappings folder.

### What M3's first part built

`envstack up --profile` and `--requires`, `envstack plan` and `envstack profiles` follow the rules above, with these details settled while building them (HONEY-216, HONEY-217):

- Mocks run as Compose services named `envstack-mock-<part>` in the instance's override file, from `wiremock/wiremock`, and count as ready once `/__admin/health` answers. A mock whose folder is missing is a warning when the stack file loads and a failed part at `up`.
- A `serve` stub is a small listener Envstack runs on the host (`envstack __stub`), stopped by `down` like any service. It looks up who connected when the connection opens, so a caller that sends data is named by the service Envstack started (or its process name) in a warning from `up` and `health`.
- A `set` stub's keys go into the config file of each service with a `config:` block that needs the part (HONEY-218). For a service with no `config:` block, they become environment variables of the services that need the part, so keys there must be valid variable names (`CACHE_ENABLED`, not `cache.enabled`). An `env:` key that points at a part that doesn't run is left out and listed under `unset` in the plan.
- `up` on an instance that is already up, with another environment, stops the Compose services the new one doesn't need and keeps the rest, but still builds and starts the host services again, as `up` always has. Leaving an instance that already matches as it is belongs to `envstack ensure`, which is what `proofstack run` calls.
- `lint` doesn't check profiles yet; `up`, `plan` and `profiles` refuse a profile that names an unknown part or a mode the part doesn't support, with exit 2.

### Service config files

Many repos keep connection details in a config file, often `config/local.yaml`, rather than in environment variables. Envstack works with that file instead of replacing it. The `config` block names the file, how the service finds it, and which keys to set:

```yaml
services:
  console:
    go: ./cmd/console
    config:
      file: config/local.yaml
      pass: { env: CONFIG_FILE }       # or { arg: --config }, or { workdir: true }
      set:
        http.addr: ":${port}"
        database.url: "${postgres.url}/console?sslmode=disable"
        pulsar.service_url: "${pulsar.url}"
        aerospike.hosts: ["${aerospike.url}"]
        services.integration.url: "${integration.url}"
```

On `up`, Envstack reads the committed file, sets each key, and writes the result to `.envstack/<instance>/config/<service>/local.yaml`. Keys it doesn't set, comments and key order are copied as they are. Each `${...}` resolves to whatever runs in that part's mode, so `${integration.url}` is the real service's address when integration is under test and the WireMock address when it is mocked, and a stubbed part's `stub.set` keys are added on top. A key that points at a part with no address in its mode, like a stub that only flips a switch, keeps its committed value. The service is told where the file is by an environment variable, a flag, or, for a service that only reads `config/local.yaml` from its working directory, by running it from a copy of its config folder under `.envstack/`. The committed file is never changed.

The committed file, as a developer keeps it:

```yaml
http:
  addr: ":8081"
database:
  url: postgres://postgres:postgres@localhost:5432/console?sslmode=disable
pulsar:
  service_url: pulsar://localhost:6650
aerospike:
  enabled: true
  hosts: ["localhost:3000"]
  namespace: console
services:
  integration:
    url: http://localhost:8082
log:
  level: debug
```

What Envstack writes for the plan above, instance `main`, ports auto:

```yaml
# Written by envstack: stack adtracer, instance main, plan HONEY-127.
# From config/local.yaml. Don't edit; see `envstack config show console --diff`.
http:
  addr: ":51824"
database:
  url: postgres://postgres:adtracer@127.0.0.1:55432/console?sslmode=disable
pulsar:
  service_url: pulsar://127.0.0.1:56650
aerospike:
  enabled: false                    # stub
  hosts: ["127.0.0.1:3000"]         # unchanged: nothing runs here
  namespace: console
services:
  integration:
    url: http://127.0.0.1:58082     # mock: WireMock with mocks/integration
log:
  level: debug
```

`envstack config show console --diff` prints the generated file and its difference from the committed one. `plan` and `up` warn when a `set` key isn't in the committed file, which catches a renamed key before a service starts with the wrong address; `lint` reports it too, as `set-key-missing`.

Settled while building it (HONEY-218):

- The file is written just before the service starts, on `up` and on `restart`, as `.envstack/<instance>/config/<service>/<file name>`, readable only by the user since it can hold passwords. Its first lines name the stack, the instance and the profile or plan, and say the source file.
- `pass: { workdir: true }` copies the folder that holds the config file to `.envstack/<instance>/run/<service>/`, keeping its path from the stack file's folder, writes the file there and runs the service from that folder. A command given as a path from the stack file's folder, such as a built Go service, is rewritten so it still names the same program. A config file at the top of the stack file's folder brings only itself. A path passed by `env` or `arg` is then given from the run folder, the ready check still runs where it would have, and other relative paths in the command are read from the run folder.
- A key the stack file sets to a real address wins over a stub's key of the same name; a key left at its committed value because its part has no address takes the stub's value.
- Values keep the committed file's quoting, type and the comments beside them, so `port: 8080` set from `${port}` stays a number. A value with an anchor keeps it; a path through an alias sets the anchored value, and a key a merge key (`<<: *base`) brings in is set in the mapping itself. Keys the file doesn't have are added as nested mappings at the end of their parent.
- A stub's keys are resolved and masked in `plan` like the stack file's own keys.
- A config file outside the stack file's folder, or a `config:` block with no `file:`, is refused when the stack file loads.
- Only `.yaml` and `.yml` files are written in v0.1. Any other config file is refused when the stack file loads, with exit 2 and the formats Envstack writes; a config file that isn't there is refused the same way.

Settled while building instances (HONEY-198):

- `up --ports auto` gives a host service that fixes `port:` a free port, and gives each compose dependency that fixes a host port every one of its container ports on 127.0.0.1 with a host port Compose picks. The instance's override file replaces the compose file's ports list with Compose's `!override` tag, since a plain list would be merged with the fixed one. The instance remembers that it was started this way, so `health` and `restart` resolve the same addresses.
- The next `up` of an instance asks for the same ports again, host services' and Compose's, each for the same part, while it is free or still the instance's own and isn't a port the stack fixes; otherwise that part takes a new one. Without `--ports`, `up` keeps the mode the instance last used. The `!override` tag needs Docker Compose 2.24.4 or later.
- Without `--file` or `--instance`, a command reads `ENVSTACK_FILE` and `ENVSTACK_INSTANCE` before falling back to `envstack.yaml` and `main`. `exec` sets `ENVSTACK_INSTANCE`, so an envstack run inside it lands on the same instance, and Proofstack sets both for its seed steps.
- `--instance auto` is the git worktree's folder name, lower-cased with anything but letters and digits turned into `-`, and is refused outside a git checkout. A name too long for 31 characters is cut and ends in a short hash of the worktree's path.
- `up`, `down`, `restart` and `health` take the instance's lock and write who holds it into the lock file. A second command waits 3 seconds, then exits 2 naming the holder's process and command line. `ENVSTACK_LOCK_WAIT` changes the wait.
- `status` lists every instance with a saved state beside the stack file, with whether it is up, whether it has free ports, and its addresses.
- `config show` refuses with exit 2 a service with no `config:` block, or one whose file hasn't been written on that instance yet. `envstack init` drafts the `set` block by matching values in the config file (hosts, ports, URLs) against the dependencies it found. YAML comes first; JSON, TOML and `.env` files follow the same rules later.

## Health

Health has three layers, and the report shows all three:

1. **Running:** the container or process is alive.
2. **Ready:** Compose's healthcheck passes for a dependency, or the service's `ready` check passes (`http`, `tcp` or `command`, each with an interval and a deadline). An http check may name a method and what it wants back: `ready: { http: POST /ping, expect: { status: 201, body_contains: pong } }`. A dependency with no Compose healthcheck counts as ready once its container runs, and up warns about it once.
3. **Surfaces:** each surface's checks pass. This is where "the three surfaces are healthy" is proved, not just "the processes are up". An http check is tried every 500 ms for up to 10 s after the services start (3 s in `envstack health`), and a `hurl:` check runs `hurl --test --variable base_url=<surface url> FILE` from the stack file's folder, with the pinned Hurl when `tools: hurl:` is set and the one on PATH otherwise.

Every failed check reports what it expected and what its last try saw. The report's `timings` say how long the dependencies, the services and the surfaces took.

`envstack health` runs every layer again on a running stack, restarting nothing, and exits 1 when anything fails; a service whose process stopped gets the fix `envstack restart NAME`. `envstack restart NAME` stops one host service, builds it, starts it on the same port (up saves the ports it picked in the instance state), and checks it and every surface. Both write `report.json`. `envstack up` blocks until all three layers pass or one part fails.

On a failure the report names the first part that failed, in start order, because one failed database usually explains five unhealthy services. It gives that part's last 40 log lines (from `docker compose logs` or the service's own log file), the check that failed with expected and actual, and a `fix`. Known causes get specific fixes: the daemon not running, a port in use, a build that fails on the proxy certificate, an image that won't pull, a container that ran out of memory.

A report, trimmed:

```json
{
  "schema": "envstack.report/v1",
  "stack": "adtracer", "instance": "main", "healthy": false, "took_ms": 21400,
  "docker": {"started_by_envstack": true, "version": "27.x"},
  "dependencies": [
    {"name": "postgres", "state": "healthy", "url": "postgres://127.0.0.1:55432", "ready_ms": 4100},
    {"name": "pulsar-init", "state": "completed", "exit_code": 0}
  ],
  "services": [
    {"name": "console", "state": "failed", "check": "GET /healthz",
     "expected": 200, "actual": "connection refused",
     "log_tail": ["...", "listen tcp :8081: bind: address already in use"],
     "fix": "port 8081 is taken; run envstack down, or envstack up --ports auto"},
    {"name": "web", "state": "not_started", "blocked_by": "console"}
  ],
  "surfaces": [{"name": "console-api", "state": "not_checked"}]
}
```

## CLI

Built for agents first, with the same rules as Proofstack: `--json` on every command, one JSON document on stdout, errors as `{"error":{"code","message","fix"}}`, exit codes 0 ok, 1 unhealthy, 2 bad input, 3 tool missing, and every command safe to repeat.

| Command | Does |
|---|---|
| `envstack up [--profile NAME \| --requires FILE] [--instance NAME] [--ports auto]` | Start the stack, or the shape a profile or a plan asks for, run setup, check health, load the default dataset. Healthy parts are left alone. |
| `envstack plan [--profile NAME \| --requires FILE]` | Print which parts would run and in which mode, without starting anything. |
| `envstack profiles` | List the stack file's profiles and what each starts. |
| `envstack config show NAME [--diff]` | Print a service's generated config file, or its difference from the committed one. |
| `envstack health` | Check readiness and surfaces on a running stack. |
| `envstack status` | What is running for this repo, per instance, and the next command to run. |
| `envstack logs NAME [--tail N] [--grep TEXT]` | One part's log, container or host process alike. |
| `envstack env [--format dotenv\|json\|shell]` | The outputs, for Proofstack or a shell. |
| `envstack restart NAME` | Rebuild and restart one service after a code change, then check it and every surface again. |
| `envstack reset` | Back to the reset point: clone the Postgres templates, clear and reload the other stores. |
| `envstack down [--keep-data]` | Stop the services and the instance's Compose project, and free its ports. |
| `envstack exec -- CMD` | Run a command with the outputs in its environment and the pinned tools on its PATH. |
| `envstack tools` | Fetch and list pinned tools (Hurl, Playwright browsers). |
| `envstack data load NAME` / `data make FACTORY [TRAITS] [--set k=v]` | Load a dataset, or make single records; captured ids join the vars. |
| `envstack data snapshot [NAME]` / `data restore [NAME]` | Save the current data as a named reset point, or go back to one. |
| `envstack data infer` / `data lint` | Draft factories from the live schemas; flag factories that no longer match them. |
| `envstack ensure --requires JSON` | What Proofstack calls: bring up what is missing, load the dataset, return the vars. |
| `envstack init` | Draft an `envstack.yaml` from the compose file, config files, `cmd/` folders and `.env` files; with no compose file, also a compose file of official images with healthchecks. It never replaces a stack file without `--force`, and `--dry-run` writes nothing. With `--json` it returns what it found, guessed and couldn't settle, each with the file and line that suggested it, and lints what it wrote. |
| `envstack compose write` / `compose eject` | Write `compose.envstack.yaml` from the stack file; or hand it over to the repo and switch to the layered mode. |
| `envstack lint` / `envstack schema [stack\|report]` / `envstack guide` | Check the stack file, print the stack file's or the report's JSON Schema (`schema/envstack/`), print a short how-to for agents. |
| `envstack explain [TOPIC]` | List everything Envstack can do, by area, each with its command and MCP tool; the same list `proofstack explain` gives for Proofstack. |
| `envstack version` | The version, commit and schema versions (`envstack.stack/v1`, `envstack.report/v1`). |
| `envstack mcp` | Serve the commands as MCP tools. |

A typical agent session:

```sh
envstack up --json                              # → healthy in 21 s, 3/3 surfaces, two_advertisers loaded
# ...agent changes cmd/console...
envstack restart console --json                 # → console ready in 2 s, surfaces still healthy
envstack exec -- proofstack run tests/e2e/HONEY-127 --vars .envstack/main/vars.env --json   # its checks read the stores via the vars
envstack reset --json                           # → back to two_advertisers in 0.2 s
envstack down --json
```

## Instances

Every run belongs to an instance, `main` by default, or named after the git worktree with `--instance auto`. An instance is a Compose project of its own (`envstack-<stack>-<instance>`), so its containers, networks and volumes never clash with another's. With `--ports auto`, Compose publishes dependency ports on free host ports and Envstack picks free ports for the host services; both are recorded and reused on the next `up` while they stay free. Logs, reports and vars live under `.envstack/<instance>/`. A lock file per instance stops two `up`, `down` or `reset` calls from racing each other.

## Extending Envstack

- **Any Compose service is a dependency.** A new database, broker or mock needs no Envstack code: add it to the compose file with a healthcheck and list it under `dependencies`.
- **Any program is a service.** `go:` covers Go packages; `command:` runs anything else with a readiness check.
- **Any check is a Hurl file or a command.** Surface checks and `ready` checks take Hurl files and commands as well as plain HTTP.
- **Stores:** Postgres, Aerospike, Redis, Pulsar, WireMock and HTTP are built in. Data in anything else plugs in as a store plugin, `envstack-store-NAME` on PATH, with the same JSON-over-stdin shape as Proofstack's plugins and a conformance suite. See [docs/store-plugins.md](../store-plugins.md).

## Seed data

Seeding is the hard part of a test environment, and the part that rots first. Every repo grows a `seed.sql`, a fixtures folder and a few helper functions, and none of them agree. Envstack treats seed data as a system with three layers: **stores**, **factories** and **datasets**, plus **reset points** to get back to a dataset fast.

### Stores

A store is a place data lives, with a small, fixed interface: `insert`, `clear` and `schema`. Built-in stores:

| Store | Backed by | Notes |
|---|---|---|
| `postgres` | a Postgres dependency and database | tables and columns from the live schema |
| `aerospike` | a namespace and set | bins and keys; TTL per record |
| `redis` | a Redis dependency | strings, hashes, sets |
| `pulsar` | a topic | `insert` publishes; reads use a reader from the earliest message |
| `http` | any service in the stack | `insert` calls the service's own API, so its rules and side effects run |
| `wiremock` | a WireMock dependency | adds stubs and reads recorded requests |

A store is named `dependency.database.table` (or the store's equivalent), so a factory says `store: postgres.console.campaigns` and Envstack knows how to reach it from the URLs in the stack file. Store adapters use plain Go clients; they don't need tools installed on the machine.

### Factories

A factory knows how to make one kind of record with sensible defaults. Factories are written in YAML (decided by Justin on Dec 14), so agents and people can read and edit them, Proofstack plans can name them, and one file serves a repo in any language. They live in `envstack/factories/*.yaml` in the app repo.

```yaml
# envstack/factories/console.yaml  (Ad Tracer's console tables)
advertiser:
  store: postgres.console.advertisers
  fields:
    id: { uuid: true }
    name: "Advertiser ${seq}"
    currency: USD
    time_zone: America/Chicago
  traits:
    west_coast: { time_zone: America/Los_Angeles }

campaign:
  store: postgres.console.campaigns
  fields:
    id: { uuid: true }
    advertiser_id: { ref: advertiser }     # makes an advertiser unless one is given
    name: { fake: catchphrase }
    objective: { one_of: [awareness, traffic, conversions] }
    daily_budget_cents: 25000
    start_date: { today: true }
    platforms: [social, search]
    status: active
    version: 1
  traits:
    paused: { status: paused }
    big_budget: { daily_budget_cents: 5000000 }
    synced:
      also:                                # side effects in other stores
        - store: postgres.console.campaign_sync
          each: "${self.platforms}"        # one row per platform
          record: { campaign_id: "${self.id}", platform: "${item}", status: synced, version: 1 }
        - store: pulsar.console/campaign-events
          record: { type: campaign.synced, campaign_id: "${self.id}" }

campaign_via_api:
  extends: campaign
  via: api                                 # create through the console's own API instead
  store: console                           # the http store for the console service
  request: { method: POST, path: "/v1/advertisers/${advertiser_id}/campaigns", body: "${fields}" }
  capture: { id: "$.id" }
```

The names are Ad Tracer's real tables; the API path is illustrative.

What a factory gives you:

- **Defaults with overrides.** Any field can be set at the call site; everything else uses the default.
- **Sequences and fake data, reproducibly.** `${seq}` counts per load; `fake:` generators take a seed, so the same dataset makes the same rows every time and a failing run can be replayed exactly.
- **Traits.** Named bundles of overrides (`paused`, `synced`) that stack: `campaign: [synced, big_budget]`.
- **References across records.** `ref:` builds the parent record if none is given, or reuses one you name, so a campaign never points at a missing advertiser.
- **Side effects across stores.** `also:` writes the records that would exist elsewhere, such as the per-platform sync rows and the Pulsar event, so the data is consistent the way the real system would leave it.
- **Through the front door or the back door.** `via: store` writes straight to the database, which is fast. `via: api` goes through the service's own API, which is slower but runs the real rules.
- **Captured values.** Every record a factory makes is kept by name for the rest of the load, so later records and outputs can refer to `${acme.id}`.
- **An escape hatch for computed values.** When a field needs real logic, such as a budget split across platforms or a date that depends on another field, `fn:` calls a small script with the record so far as JSON on stdin and takes the value from stdout: `daily_budget_cents: { fn: scripts/split_budget.sh }`. The script runs with the same seed, so the data stays reproducible. Most factories never need it.

### Datasets

A dataset is a named, reusable scene made from factories, and it can include other datasets.

```yaml
# envstack/datasets/two_advertisers.yaml
two_advertisers:
  include: [platforms_happy]              # another dataset: WireMock stubs that accept everything
  make:
    acme: advertiser
    globex: { advertiser: [west_coast] }
    acme_spring: { campaign: [synced], advertiser_id: "${acme.id}" }
    acme_paused: { campaign: [paused], advertiser_id: "${acme.id}" }
    many:        { campaign: [big_budget], count: 50, advertiser_id: "${globex.id}" }
  outputs:
    advertiser_id: "${acme.id}"
    synced_campaign_id: "${acme_spring.id}"
```

`envstack data load two_advertisers` loads it; `outputs` join the vars file, so a Proofstack plan can use `{{synced_campaign_id}}`.

### Reset points

Every test should start from a known state, and rebuilding a dataset through factories each time is slow. So a loaded dataset becomes a **reset point**:

- **Postgres:** each database is copied into a template database (`CREATE DATABASE ... TEMPLATE`). `reset` drops the working database and clones it from the template again. Measured on Dec 14 on a 25 MB database: about 0.1 s for the clone against 0.7 s for a dump and restore. This is the same idea pgtestdb uses for Go tests, and it needs no tagging of rows.
- **Other stores:** Aerospike sets, Redis keys and WireMock stubs are cleared and reloaded from the dataset's records, which Envstack keeps from the load. Pulsar topics are recreated empty, then the dataset's messages are published again.
- **Named reset points:** `data snapshot NAME` saves the current state under a name, for scenes that are slow to build through the API, and `data restore NAME` goes back to it.

Tests that need isolation from each other inside one reset point use fresh ids from the factories, which is the normal case, or call `reset` between scenarios.

### Starting factories from what already exists

Writing factories by hand for every table is the reason seed data rots. `envstack data infer` reads the live schema of each store (Postgres tables, foreign keys, enums and check constraints; recent Aerospike records; a service's OpenAPI file) and drafts a factory per table with types, references and plausible defaults. The agent or a person then trims it. `envstack data lint` flags a factory that no longer matches the schema after a migration, which is when hand-written fixtures usually break silently.

## Checks belong to Proofstack

Decided by Justin on Dec 14: checking what a test did to the data is Proofstack's job, after the test, through HONEY-180 and the tickets that grow it to the other stores (HONEY-209, HONEY-210). Envstack seeds the data before the test and checks nothing but health.

What Envstack gives Proofstack for this is the connection details. For every store it started, it writes a var with the address and credentials of that instance, so a Proofstack check names a connection and never a hard-coded address:

```sh
# .envstack/main/vars.env (excerpt)
PG_CONSOLE_URL=postgres://postgres:adtracer@127.0.0.1:55432/console?sslmode=disable
PULSAR_URL=pulsar://127.0.0.1:56650
AEROSPIKE_HOSTS=127.0.0.1:53000
WIREMOCK_PLATFORMS_URL=http://127.0.0.1:58080
```

A Proofstack plan then checks the stores after a step, in each store's own words. A sketch; the exact step format is Proofstack's to design in HONEY-180, HONEY-209 and HONEY-210:

```yaml
- id: sync-rows-written
  kind: sql
  connection: PG_CONSOLE_URL
  query: SELECT platform, status FROM campaign_sync WHERE campaign_id = :id ORDER BY platform
  params: { id: "{{synced_campaign_id}}" }
  expect: { row_count: 2 }

- id: campaign-event-published
  kind: data
  store: pulsar
  connection: PULSAR_URL
  topic: console/campaign-events
  match: { campaign_id: "{{synced_campaign_id}}" }
  expect: { count: 1 }
  eventually: 10s
```

The ideas from the earlier passes carry over to Proofstack's side: native reads per store (SQL, Aerospike keys, Redis keys, Pulsar messages, WireMock's recorded requests), one shared expectation layer (partial match with a diff, counts, exists, eventually), and read-only access. Because the checks live in Proofstack, they show up as steps on the evidence page with Expected and Got, like every other step.

## Proofstack integration

Envstack and Proofstack live in one repo but stay separate tools with separate CLIs, joined by small, written contracts. Each works without the other.

- **Plans say what they need.** A Proofstack plan declares `requires`: the stack, the services under test, any modes that differ from the defaults, the dataset and the surfaces it uses (see Profiles, modes and service config). `proofstack run` calls `envstack ensure` with that block once per distinct environment in the plan, which works out the rest of the environment, brings up whatever is not already in that shape, resets to the dataset and returns the vars. If Envstack is not installed, Proofstack says so and runs against whatever `--vars` it was given, as today.
- **Seed steps from Envstack, checks from Proofstack.** Proofstack gets a `seed` step kind backed by the Envstack CLI, which makes records with factories or loads a dataset inside a scenario. Checking afterwards is Proofstack's own (see Checks belong to Proofstack). So a requirement like "When a draft is submitted, the system shall mark each platform pending and publish a campaign event within 10 seconds" becomes four steps: `seed` an advertiser with an open draft, submit it with Hurl, a Postgres check on the sync rows, then a Pulsar check with `eventually: 10s`, both through the connection details Envstack wrote.
- **Evidence says what it ran against.** Every Proofstack run records an `environment` block in its Run IR: the stack name, instance, every part with its mode, image digests of the dependencies, the git commit of the services, the health report at the start of the run, and the dataset name with a hash of its factories. The evidence page shows it, so two runs on different data or different images can be told apart.
- **Vars and tools.** `outputs` and dataset `outputs` become the vars file that `proofstack run --vars` reads, and pinned tools come through `envstack exec`, which is how a plan runs locally with the same Hurl as CI (HONEY-181).
  `exec` passes each output as `PROOFSTACK_VAR_<name>`, the name unchanged, plus `ENVSTACK_INSTANCE` and `ENVSTACK_VARS`, the vars file's path. It runs only on an instance whose parts are all still running, and exits with the command's own code (128 plus the signal when a signal ended it); Ctrl-C and SIGTERM are passed on to the command. Tools are pinned like this, with the sha256sum of each platform's download; `hurl` needs no URL, and any other tool gives `url` and, for an archive, `path`, both of which may use `{version}`, `{os}` and `{arch}`. Downloads are kept under `ENVSTACK_CACHE`, or `envstack` in the user's cache folder, one folder per version and checksum.

  ```yaml
  tools:
    hurl:
      version: 8.0.1
      sha256:
        linux/amd64: cac7c467…0c06
        darwin/arm64: b57928e2…bbbb
  ```
- **One loop for an agent.** `envstack up` → `proofstack run` → evidence page → `envstack reset` → next plan, with `stack-debug` when anything fails. CI runs the same commands.

## Agent skills

Shipped in the same Claude Code plugin as Proofstack's skills. The skills stay thin because the CLI explains itself:

- **stack-up:** bring the stack up, read the report, fix what the report points at, and confirm every surface is healthy before any test runs.
- **stack-debug:** when a health check or a test fails, read the failing part's logs, find the cause, fix it in the repo, the compose file or the stack file, and try again with a cap.
- **stack-onboard:** set a new repo up for Envstack from nothing, and keep at it until the stack is healthy. See Onboarding a new repo, below.
- **stack-data:** draft factories with `data infer`, trim them, and build the datasets a set of requirements needs.

### Onboarding a new repo

Asked for by Justin on Dec 14 (HONEY-220): point an agent at a repo that has never seen Envstack, and it works out the setup on its own, tries to start everything, fixes its own setup until the stack is healthy, and leaves the repo ready for Envstack and Proofstack from then on. The `stack-onboard` skill does this, using only Envstack commands:

1. **Read the repo.** `envstack init --json` looks at the compose files (with any override file), config files such as `config/local.yaml`, Go main packages under `cmd/`, Makefiles, Dockerfiles and `.env` examples. It drafts `envstack.yaml` and returns what it found: dependencies, services, config files, ports, health endpoints and the variables they read, each with the file and line that suggested it. With a compose file it drafts the layered mode; without one it also drafts a compose file of official images, each with a healthcheck.
2. **Finish the draft.** The skill checks the draft against those findings and fills what `init` couldn't settle: services with `go:` for Go main packages and `command:` for anything else (a Makefile target, a Node script), `needs`, `config` blocks that match the config file's hosts and ports to the dependencies, and a `ready` check per service.
3. **Try, read, fix, try again.** It runs `envstack up --json`, reads the report's first failure and its `fix`, changes only Envstack's own setup files (the stack file, mock mappings, seed files) and tries again, up to a cap (8 tries by default). In the generated mode it fixes the stack file and lets `up` write the compose file again, never the written file itself. It stops at once, without using its tries, when the fix belongs to someone else: a change to the repo's code or to its own compose file (it says which change; `stack-debug` may make those, onboarding doesn't), or a variable only a person can set, such as an API key (it names the variable).
4. **Fill in the rest.** Once the stack is healthy: a surface check per public surface (the UI and each public API, not internal services or mocks), one profile per service under test, and starter factories drafted with `data infer` from the live schemas, trimmed to the tables the services use.
5. **Hand it over.** It leaves everything on a branch as a pull request, never on the default branch. The description lists each file it wrote and why, the health report, the variables a person still has to set (it never writes a secret value), and anything it couldn't get working.

After that the repo is ordinary: `envstack up` brings it up, and Proofstack plans can name its profiles. Ad Tracer is the first repo to onboard this way, from a branch with no `envstack.yaml`, and a small repo with no compose file is the second.

## Repo layout

Envstack is part of the Proofstack repo, in its own folders. Only the new paths are shown:

```
cmd/envstack/                the CLI
envstack/stackfile/          parse, validate, resolve ${...}, start order
envstack/composegen/         presets and the generated compose file, write and eject
envstack/docker/             find or start the daemon, proxy certificate, install hints
envstack/compose/            compose project per instance: up --wait, ports, override file, logs, down
envstack/proc/               host services: go build, run, restart, logs, pid tracking
envstack/health/             checks, surfaces, the report
envstack/instance/           project names, ports, locks, folders
envstack/profile/            profiles and plan requires: which parts run, in which mode
envstack/svcconfig/          read a service's config file, set keys, write the instance copy
envstack/stub/               tcp and http stub listeners; WireMock in the override file
envstack/tools/              pinned tools: fetch, checksum, cache
envstack/store/              store adapters: postgres, aerospike, redis, pulsar, http, wiremock
envstack/factory/            factories, traits, refs, sequences, seeded fake data, also-effects
envstack/dataset/            datasets, outputs, reset points (Postgres templates), infer
schema/envstack/             stack.v1, report.v1, factory.v1, dataset.v1 JSON Schemas
agents/claude-code/          the same plugin, plus stack-up, stack-debug, stack-onboard and stack-data
examples/envstack/           small stacks, including kitchen-sink (every store at once)
docs/envstack/               this design, and later the CLI reference
```

One Go module and one release: GoReleaser builds both binaries for macOS and Linux (Windows is out for Envstack v0.1). Nothing under `cmd/proofstack/`, `core/` or `formats/` imports `envstack/`, and a CI check enforces it, so Proofstack keeps building and running without Docker. Proofstack reaches Envstack only through the `envstack` command and the contracts under Proofstack integration.

## How we keep it honest

- **The kitchen-sink stack:** a compose file with Postgres, Pulsar, Aerospike, Redis and WireMock, two small Go services that use all of them, a surface check that writes through one and reads back through the other, and a dataset whose factories touch every store. It runs on every PR.
- **Store conformance:** every store adapter inserts, clears and reports its schema the same way, in CI.
- **Both stack file modes:** the kitchen-sink stack runs once layered on its own compose file and once generated from presets, and both must give the same health report.
- **Same seed, same data:** loading a dataset twice with the same seed gives identical rows; a golden test guards it. Resetting from the Postgres templates gives the same rows as a fresh load.
- **Cloud sandbox as a test bed:** CI on GitHub's runners covers Docker that is already running; a scripted run in a cloud sandbox covers starting the daemon and the proxy certificate.
- **Ad Tracer as the real user:** once M1 lands, Ad Tracer runs healthy from a cloud sandbox with Envstack; once M6 lands, its E2E job switches to Envstack and its plans keep passing.
- **Proofstack on itself:** every Envstack ticket in the Proofstack Linear project carries EARS requirements, and its plan and evidence pages get attached once the CLI can run them.

## Milestones

| | Milestone | Done when |
|---|---|---|
| M0 | Design and skeleton | This doc merged, CLI skeleton with `--json` and exit codes, stack file schema, CI. |
| M1 | Compose and host services | Stack file over a compose file, Docker bootstrap and proxy certificate, `compose up --wait` for dependencies, Go services built and run on the host, `up`, `down`, `status`, `logs`; Ad Tracer healthy in a cloud sandbox. |
| M2 | Health report | Readiness and surface checks, the JSON report with first-failure diagnosis and fixes, `health`, `restart`. |
| M3 | Profiles, modes and service config | Modes per part (real, mock with WireMock, stub), profiles, the environment worked out from a plan's `requires`, generated config files with `config show`, `plan`; Ad Tracer runs as console-only and integration-only. |
| M4 | Instances and reset | A Compose project per instance, `--ports auto`, locks, reset points with Postgres templates, `reset`. |
| M5 | Data: stores, factories and datasets | Store adapters, YAML factories with traits, refs, sequences, seeded fake data, `also` and `fn:`, datasets with outputs, `data load/make/snapshot/restore`, `data infer` from Postgres, the kitchen-sink stack and store conformance; Ad Tracer's console seeded from factories. |
| M6 | Proofstack integration | Vars, including connection details for every store; pinned tools and `exec`; `ensure` for plans that declare `requires`; the `seed` step in Proofstack; `environment` in evidence; Ad Tracer's E2E job runs on Envstack. |
| M7 | Generated compose file | Presets, the generated mode, `compose write` and `compose eject`, `init` for a repo with no compose file; the kitchen-sink stack passes in both modes. |
| M8 | Skills and v0.1.0 | `init`, `guide`, `lint`, `mcp`, the four skills tried end to end, Ad Tracer and a repo with no compose file onboarded from nothing by `stack-onboard`, release pipeline. |
| Done | Run without Docker | The native driver (HONEY-193): each dependency's `native:` block runs it as a local process, with data and logs under `.envstack/INSTANCE/`. Recipes and fetched binaries (HONEY-194): `recipe: postgres`, `redis`, `pulsar` or `wiremock` is a whole native block. Pulsar and WireMock come from their official releases into the shared cache (`ENVSTACK_CACHE`, or a mirror folder in `ENVSTACK_FETCH_MIRROR`), checked against checksums pinned in envstack; Postgres and Redis publish no binaries, so they come from the system with an install hint when missing. Go services rebuild only when their source changes. |
| Later | Store plugins | A JSON-over-stdin protocol for stores Envstack doesn't ship, with the same conformance suite. |

## What changed in this pass

Justin asked for a deeper look on Dec 14. Testing in the cloud sandbox showed the Docker daemon can be started there, which removed the main reason for a native driver. So this pass:

- **Uses Compose** for every dependency, through the repo's own compose file, instead of Envstack's own recipes and two drivers.
- **Runs the repo's Go services on the host**, which is faster to build and restart and avoids the proxy certificate inside image builds.
- **Resets with Postgres template databases** instead of tagging every row with a run id.
- **Uses each store's own queries** for checks, with one shared expectation layer, instead of a query language that compiles to every store. (Those checks have since moved to Proofstack; see Decided on Dec 14.)
- **Cuts** the native driver, fetched server binaries, recipes, the recipe plugin protocol and the cross-store query language. Running without Docker and store plugins move to Later.

The cost: Envstack needs Docker wherever it runs, which on a Mac means Docker Desktop, OrbStack or Colima.

### Added after the third pass: profiles, modes and the plan

Justin added two things on Dec 14. His work repos keep connection details in a config folder with a `local.yaml`, and a test often needs only part of the system: one service alone, or two services with external APIs mocked and unused stores stubbed. And the environment should come from the Proofstack plan, so Envstack knows exactly what a test needs. That became Profiles, modes and service config, milestone M3, with the later milestones moved down one. Because the plan format is now shared, Justin also agreed to move Envstack into the Proofstack repo, as its own folder and command, and its tickets into the Proofstack Linear project.

### Decided on Dec 14

- **Checks moved to Proofstack.** Proofstack checks the stores after a test (HONEY-180, HONEY-209, HONEY-210); Envstack seeds data and hands over connection details. The old M6 Checks milestone is gone, so Proofstack integration is now M6.
- **Factories in YAML,** with `fn:` as the escape hatch for computed values.
- **Either stack file shape.** Layered on an existing compose file first (M1), and a generated compose file for repos without one (new M7).

## Open design questions

1. **Services on the host or in Compose too.** Host processes are proposed for speed. A repo that wants its services in containers can list them as dependencies instead, at the cost of image builds.
2. **Direct writes or the API by default?** `via: store` is fast and can build states the API can't reach; `via: api` runs the real rules. The proposal is store by default and API per factory, with `lint` warning when a store-made record breaks a rule the schema can see.
3. **What a stub may be.** The proposal allows a config switch (`set`), a TCP listener that accepts and logs, and an HTTP listener that answers 200. A TCP stub can't answer a real protocol, so a client that sends a request at startup will fail on it; the switch is the safer choice wherever the service has one.
4. **When a plan's scenarios disagree.** The proposal groups scenarios by environment and brings the stack to each shape in turn. The other way is to run the union of what every scenario needs once, which is faster but tests less precisely.
5. **UI builds:** build once on `up` and serve the files from the Go service (Ad Tracer's plan), or run a dev server with hot reload. v0.1 builds once; a dev mode can follow.

## Name

**Envstack**, picked by Justin on Dec 14: the environment stack that sits beside Proofstack. Other ideas on the way: Rigstack and Proofbench. Not yet checked against npm or trademarks.

## Decisions

1. ~~Name~~ **Decided Dec 14:** Envstack.
2. ~~Own repo or Proofstack's~~ **Decided Dec 14:** in the Proofstack repo, as its own folder and command, because the plan format is now shared.
3. ~~Build on Compose or our own drivers~~ **Decided Dec 14:** lean on Compose.
4. ~~Stack file shape~~ **Decided Dec 14:** support either. Layered on the repo's compose file first; a generated compose file for repos without one.
5. ~~Who checks the data after a test~~ **Decided Dec 14:** Proofstack (HONEY-180, HONEY-209, HONEY-210). Envstack seeds data and hands over the connection details.
6. ~~Factories in YAML or code~~ **Decided Dec 14:** YAML, with `fn:` for computed values.
7. Whether HONEY-181 (running plans locally) becomes an Envstack ticket or stays as it is in Proofstack. Left alone until Justin says.

Settled while building reset points (HONEY-199):

- `up` saves point `reset` once every part is healthy, after the services start, so whatever they set up on start (migrations) is part of it. A point that already exists, as after `down --keep-data`, is kept. A failed save only warns, because the stack itself is fine.
- Postgres: each user database is copied to `<db>__es_<point>` inside the same server with `CREATE DATABASE ... TEMPLATE`, so a restore is a file copy that takes well under a second for test-sized data. Connections to the database are refused and the open ones closed for the copy; the report counts them. The copies refuse connections, live in the same volume, and go when `down` removes the volumes. Names must fit Postgres's 63 bytes, so point names are 21 characters at most.
- Redis: each key is saved with `DUMP` and its TTL to `.envstack/<instance>/points/<point>/`, and restored with `FLUSHDB` and `RESTORE ... REPLACE`.
- WireMock mocks go back to their mapping files and lose their request log on restore.
- Aerospike and Pulsar are listed as `not_reset` when nothing loaded them; a point saved by `up` or `data load` puts back the records a dataset wrote (HONEY-207).
- `reset`, `data snapshot` and `data restore` write the health report with a `reset` section, check every service and surface again, and restart nothing. A service has to open a new connection when its old one was closed; a pool does this by itself.
- `down` without `--keep-data` forgets the points. `--keep-data` only keeps Postgres data in a named volume: an anonymous volume is replaced on the next `up`.

Settled while building store adapters, part 1 (HONEY-205):

- `data stores`, `data schema STORE`, `data insert STORE RECORD` and `data clear STORE` work on an instance that is up. They change no file of the instance, so they hold its lock only to read it.
- A Postgres store is one table, named `<dependency>.<database>.<table>` (`<database>.<schema>.<table>` outside `public`). Values go in as text cast to the column's own type, so uuid, numeric, enum, array and json columns all take plain JSON. The row comes back with `to_jsonb`, so generated keys and defaults show. Clear is `TRUNCATE ... RESTART IDENTITY CASCADE`. Postgres's own error is the refusal.
- A Redis store is a database, or a key pattern after the dot (`cache.session:*`). A record is `{key, value, ttl_ms}`: a string value is a string, an object a hash, a list a set. Clear deletes the matching keys only.
- A mock's store is its WireMock stubs: a record is a stub mapping, and clear puts the stubs back to the mapping files and empties the request log.
- A host service's store is its HTTP API: a record is `{method, path, body, headers}`, a status of 400 or more is a refusal, and it has nothing to clear.
- Exit codes: a refused record or a store that doesn't exist exits 2; a store on a part that isn't healthy exits 1 and points to `envstack health`.
- Aerospike and Pulsar come in part 2, with a stack that has every kind (HONEY-197).

Settled while building store adapters, part 2 (HONEY-205, HONEY-197):

- An Aerospike store is one set, named `<dependency>.<namespace>.<set>`. A record is `{key, bins, ttl_s}`, where `ttl_s: -1` means never expire; the key is sent with the record, and the record is read back so its bins, time to live and generation show. Lists and maps go in as Aerospike lists and maps. The schema is the bins seen in up to 100 sampled records. Clear truncates the set by the server's own clock. The Go client is pinned at v8.2.0.
- A Pulsar store is one topic, named `<dependency>.<topic>` (`public/default`) or `<dependency>.<tenant>/<namespace>/<topic>`. It goes through the admin REST port, so no Pulsar client library is needed. A record is `{value, key, properties}`; insert makes the topic if it's missing and returns the message id. Clear skips every subscription's backlog, then truncates the topic. The schema comes from the topic's registered schema, with each subscription's backlog in the note. Topic names are escaped in every URL; a broker 404 is not found and a 5xx is unreachable.
- Reset points don't snapshot Aerospike or Pulsar; since HONEY-207 a point keeps the records a dataset wrote to them and writes those again after clearing.
- The kitchen-sink example runs one of every store with two Go services, and its surface check writes an order through one service and reads it back from every store through the other. CI takes it down after the plan, and on a failure shows and uploads its report and log tails.

Settled while building factories (HONEY-206):

- The package is `envstack/factory`. Factories live in `envstack/factories/*.yaml` beside the stack file, and each file is checked against `envstack schema factory`.
- `envstack data factories` lists them without an instance. `envstack data make FACTORY[:TRAIT,...] [TRAIT...] [--set FIELD=VALUE]... [--count N] [--as NAME] [--seed N] [--now TIME]` writes records into an instance that is up.
- Store names are the store adapters' own (`db.console.campaigns`, `bus.campaign-events`).
- A field whose name starts with `_` is a helper: other fields can use it, but it isn't written.
- Fields are made lazily, in sorted order, so `${self.F}` and a bare `${F}` both work whatever order they are written in. A string that is exactly one `${...}` keeps the value's type; `$${` writes a literal `${`.
- Generators are `uuid`, `now`, `today`, `one_of`, `fake`, `int`, `ref` (`factory` or `factory:trait,trait`, with an optional `field`) and `fn`. A `--set` value replaces the generator, so a set `advertiser_id` makes no advertiser.
- The instance keeps factory state (each factory's sequence, the records named with `--as`, and a load count) in `.envstack/<instance>/factory-state.json`. Reset and restore put back the state saved with the point (none for an older point); `down` without `--keep-data` clears it. The same seed from the same state makes the same records; a seeded run fixes now to the start of today in UTC unless `--now` says otherwise.
- A refusal names the factory, the trait or caller that set the field, and the field the store blamed.
- `via: api` writes through a host service's HTTP store; its captures override the fields it returns.
- Writing a dataset's records out as plan variables is left to datasets (HONEY-207).

Settled while building datasets (HONEY-207):

- The package is `envstack/dataset`. Datasets live in `envstack/datasets/*.yaml`, each checked against `envstack schema dataset`. A dataset has `description`, `include`, `make` and `outputs`. A `make` entry is `factory`, `factory:trait,trait`, or `{factory: [traits], FIELD: VALUE, count: N}`; entries are made in the order written, after every included dataset, and a counted entry makes `NAME_1` to `NAME_N`.
- Every dataset in the folder is checked on every load, so a broken file stops all of them. Two datasets in one load that make the same record name are refused with both names, as is an include cycle.
- `envstack data datasets` lists them without an instance. `envstack data load NAME [--seed N] [--now TIME]` goes back to point `base` (the data `up` started with), makes the records, saves point `reset`, writes the outputs into `vars.env` after the stack's own, and prints every record's key. A factory's `key` names the field that is its key (default `id`).
- `up` saves point `base` beside `reset`. On an older instance the first load saves it. Where the stack file sets `data.default`, an `up` that starts from empty data loads it and reports it as `dataset`; a dataset that fails only warns.
- A point keeps the factory state, so `reset` puts sequences and named records back as they were after the load. `data clear` leaves it alone.
- Aerospike and Pulsar can't be copied, so the point keeps the records the load wrote to them (`records.json`). On reset, envstack clears every store of that dependency and writes them again, and reports the store as `restored`. Clearing a Pulsar topic moves each subscription past what was there, so a subscriber sees only the dataset's messages; a reader starting from the earliest message still sees older ones.
- `down` without `--keep-data` forgets the loaded dataset with the points.

Settled while building infer and lint (HONEY-208):

- `envstack data infer [--force]` reads the live schemas of an instance that is up and drafts factories: one file per source, `envstack/factories/<source>.yaml` (`db_console.yaml`, `bus.yaml`, `console_api.yaml`). A file that exists is kept unless `--force` is given, and a table an existing factory already covers is skipped, so infer only fills gaps.
- Postgres: one factory per table, named for the table in the singular, with the database prefixed on a clash. Nullable columns and columns with a default or that are generated are left out. A single-column foreign key becomes `ref`; an enum or a check with literals becomes `one_of`; numeric bounds become `int`; text uses the column name (email, url, phone, currency) before falling back to `"<column> ${seq}"`. Bookkeeping tables (`schema_migrations` and the like) are skipped.
- Pulsar: one factory per topic with a registered schema; a topic with none is skipped and listed. Insert now sends the topic's schema version, so a topic with a JSON schema takes REST messages.
- A service with `openapi:` in the stack file gets one `via: api` factory per JSON `POST`, capturing `id` from the response. A path parameter is guessed to be a `ref` to the factory for the table its segment names.
- Every value infer couldn't be sure of carries a `# guess:` comment and is listed in the output, so a person or agent checks those first.
- `envstack data lint` checks each factory against the live schema: fields that are no longer columns (with the likely new name), values an enum or check refuses, refs to fields the parent lacks, and required columns a factory leaves out. API factories and stores with no schema are skipped. Problems exit 2.
- Dependencies that run once and exit (`wait: completed`) count as ready for `data make`, `data infer` and the store commands.
- Proved on Ad Tracer's console and integration databases: 14 factories drafted, each made one record, and lint was clean.

Settled while building ensure (HONEY-211):

- A plan's `requires` block has the stack file's `requires` shape (`stack`, `profile`, `under_test`, `modes`, `dataset`, `surfaces`). A scenario's own block is laid over the plan's: its modes over the plan's modes, and its dataset, services under test or surfaces in place of the plan's. Both go into `proofstack.json` (`requires`, `scenario_requires`), so every test format carries them and reading a folder back gives the same plan.
- `envstack ensure --requires FILE|JSON [--file F] [--instance N]` compares the instance's saved environment (parts, modes and surfaces) with the one asked for. The same shape and healthy: it's kept. Otherwise it runs `up` in the new shape, which keeps the Compose services both shapes share. Then the data: the dataset the block names, or the stack's `data.default` when it names none, is loaded when another (or none) is in; otherwise the stores go back to the reset point. A fresh `up` is already there.
- It prints `instance`, `started` and `why`, `data` (`loaded`, `reset` or `none`), `dataset`, `vars`, the environment and the health report. When something isn't healthy it lists the failed parts in `unhealthy` (or, when none failed, those left unstarted) and exits 1.
- `proofstack run` reads the block from `proofstack.json`. With envstack on PATH it calls `envstack --json ensure` once per environment, groups ordered by their first scenario, and passes the outputs the plan declares as vars (all of them when it declares none), over `vars.env`. `--stack` and `--instance` pick the stack file and instance. Without envstack it says so once and runs as before. A `seed` step (HONEY-212) runs `envstack data make` or `data load` itself, on the same stack and instance, and hands the made records' fields to later steps; docs/cli.md has the step's shape.
- More than one environment runs each group from a copy of the folder that holds only its scenarios, then merges the reports back into plan order. Plugins run whole folders, so a plugin folder with more than one environment is refused with a fix.
- An environment that isn't healthy stops the run before its first step: the answer is `status: not_run` with the health report and exit 1, and no run file is written.
- `run --json` lists the environments the run used under `environment`, each with its scenarios and what ensure did. HONEY-213 puts that on the evidence page.

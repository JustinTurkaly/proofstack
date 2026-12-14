# Design: Envstack, a running environment an agent can trust

Status: draft, Dec 14, 2026 (third pass: leans on Docker Compose, picked by Justin; plus profiles, modes and service config). Planning only: nothing is built yet. Build tracked in the Linear project Proofstack, under the milestones that start with "Envstack".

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
- **Checks in each store's own words.** Named checks use real SQL, Aerospike keys, Redis keys, Pulsar messages and WireMock's recorded requests, with one shared way to say what is expected.
- **Hands off cleanly to Proofstack.** Envstack writes the URLs, ports and dataset ids as a vars file that `proofstack run --vars` reads, and pins the tools a run needs, such as Hurl.
- **Only the environment a test needs.** A Proofstack plan names the services it tests; Envstack starts those for real, mocks or stubs what they call, leaves the rest off, and writes each service's config file to match.
- **Safe to run side by side.** Two agents in two worktrees can each run their own copy of the stack without port clashes.

### Non-goals (for v0.x)

- Running without Docker. Plain local processes for every dependency are listed under Later, for when a machine has no Docker at all.
- Our own way to run databases and brokers. Compose and the official images already do that well; Envstack doesn't wrap them in recipes of its own.
- A query language that spans stores. Each store keeps its own query form; only expectations are shared.
- Production or shared deployments, Kubernetes, Helm or Terraform.
- Load testing, chaos testing and race scenarios. Those can come later on top of a stack Envstack started.

## How it works

```
 compose.yaml + envstack.yaml ─► plan ─► docker ready? ─► compose up --wait ─► setup ─► build + run services ─► surfaces ─► data ─► report
  (in the app repo)            order,   start dockerd,    dependencies,         topics,   on the host, in        the UI, each  default  JSON + vars
                               ports,   proxy CA          healthchecks          migrations needs order          public API    dataset  for Proofstack
                               instance
```

1. **Read** `envstack.yaml` and the compose file it points at, and check both against Envstack's schema.
2. **Plan** which parts run and in which mode (from a Proofstack plan, a profile, or the whole stack), the start order, give each instance its own Compose project name and ports, and resolve every `${...}` reference.
3. **Make sure Docker answers.** If the daemon is installed but not running, start it. If the sandbox has a proxy with its own certificate, make it available where a build or a container needs it.
4. **Start dependencies** with `docker compose up --wait` for the services the stack file lists, so Compose's own healthchecks decide when each is ready.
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

**Docker bootstrap.** `envstack up` checks whether the daemon answers. If not and `dockerd` is installed and Envstack may start it (root, or a rootless setup), it starts it, waits for it, and logs where. If Docker is missing, it stops with exit code 3 and the install command for that machine: Docker Engine on Linux, Docker Desktop, OrbStack or Colima on a Mac.

**Proxy certificate.** Pulls work through the sandbox proxy, but builds inside containers don't trust its certificate. Envstack avoids image builds for the repo's own services, and where a compose service must be built, it passes the proxy settings and the certificate bundle into the build. The report names this as the cause when a build fails with an unknown-authority error.

**Compose stays the source of truth for containers.** Envstack never rewrites the compose file. A person can still run `docker compose up` by hand; Envstack adds the host services, surfaces, data, report and vars on top.

## The stack file

`envstack.yaml` sits beside the repo's compose file. It names the compose services the stack needs, describes the repo's own services, and declares surfaces and outputs. Ad Tracer's would look like this:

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
- **Surfaces** are what a person or a test uses from outside. Their checks are plain HTTP checks or Hurl files.
- **Outputs** and dataset outputs become the vars file Proofstack reads.

Ad Tracer's compose file already has healthchecks on every service and a `pulsar-init` container that creates the tenant, namespaces, retention and topics, so it needs no change. The services and ports above are Ad Tracer's real ones (console 8081, integration 8082, platformsim 8090 and web 8080 when fixed); the smoke Hurl files are illustrative. When Ad Tracer's platform mocks move to WireMock (HONEY-131), `platformsim` becomes a `platforms` dependency in the compose file, which is what the WireMock examples below assume.

A repo with no compose file can let `envstack init` draft a small one from a list of images, so the shape stays the same.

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

`envstack config show console --diff` prints the generated file and its difference from the committed one. `lint` warns when a `set` key isn't in the committed file, which catches a renamed key before a service starts with the wrong address. `envstack init` drafts the `set` block by matching values in the config file (hosts, ports, URLs) against the dependencies it found. YAML comes first; JSON, TOML and `.env` files follow the same rules later.

## Health

Health has three layers, and the report shows all three:

1. **Running:** the container or process is alive.
2. **Ready:** Compose's healthcheck passes for a dependency, or the service's `ready` check passes (`http`, `tcp` or `command`, each with an interval and a deadline).
3. **Surfaces:** each surface's checks pass. This is where "the three surfaces are healthy" is proved, not just "the processes are up".

`envstack health` runs layers 2 and 3 again on a running stack. `envstack up` blocks until all three pass or a deadline runs out.

On a failure the report names the first part that failed, in start order, because one failed database usually explains five unhealthy services. It gives that part's last 40 log lines (from `docker compose logs` or the service's own log file), the check that failed with expected and actual, and a `fix`. Known causes get specific fixes: the daemon not running, a port in use, a build that fails on the proxy certificate, an image that won't pull, a container that ran out of memory.

A report, trimmed:

```json
{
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
| `envstack data infer` / `data lint` | Draft factories from the live schemas; flag factories and checks that no longer match them. |
| `envstack check NAME [--param k=v] [--expect JSON] [--count N] [--exists] [--eventually 10s]` | Run a named check and compare it with an expectation. |
| `envstack ensure --requires JSON` | What Proofstack calls: bring up what is missing, load the dataset, return the vars. |
| `envstack init` | Draft an `envstack.yaml` from the compose file, `cmd/` folders and `.env` files. |
| `envstack lint` / `envstack schema` / `envstack guide` | Check the stack file, print its schema, print a short how-to for agents. |
| `envstack mcp` | Serve the commands as MCP tools. |

A typical agent session:

```sh
envstack up --json                              # → healthy in 21 s, 3/3 surfaces, two_advertisers loaded
# ...agent changes cmd/console...
envstack restart console --json                 # → console ready in 2 s, surfaces still healthy
envstack check sync_rows --param id="$SYNCED_CAMPAIGN_ID" --count 2 --json
envstack exec -- proofstack run tests/e2e/HONEY-127 --vars .envstack/main/vars.env --json
envstack reset --json                           # → back to two_advertisers in 0.2 s
envstack down --json
```

## Instances

Every run belongs to an instance, `main` by default, or named after the git worktree with `--instance auto`. An instance is a Compose project of its own (`envstack-<stack>-<instance>`), so its containers, networks and volumes never clash with another's. With `--ports auto`, Compose publishes dependency ports on free host ports and Envstack picks free ports for the host services; both are recorded and reused on the next `up` while they stay free. Logs, reports and vars live under `.envstack/<instance>/`. A lock file per instance stops two `up`, `down` or `reset` calls from racing each other.

## Extending Envstack

- **Any Compose service is a dependency.** A new database, broker or mock needs no Envstack code: add it to the compose file with a healthcheck and list it under `dependencies`.
- **Any program is a service.** `go:` covers Go packages; `command:` runs anything else with a readiness check.
- **Any check is a Hurl file or a command.** Surface checks and `ready` checks take Hurl files and commands as well as plain HTTP.
- **Stores are built in for v0.1** (Postgres, Aerospike, Redis, Pulsar, WireMock, HTTP). A store plugin protocol, for data in something else, is listed under Later; it would use the same JSON-over-stdin shape as Proofstack's plugins.

## Seed data

Seeding is the hard part of a test environment, and the part that rots first. Every repo grows a `seed.sql`, a fixtures folder and a few helper functions, and none of them agree. Envstack treats seed data as a system with three layers: **stores**, **factories** and **datasets**, plus **reset points** to get back to a dataset fast.

### Stores

A store is a place data lives, with a small, fixed interface: `insert`, `clear`, `schema`, and the native read that checks use. Built-in stores:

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

A factory knows how to make one kind of record with sensible defaults. They live in `envstack/factories/*.yaml` in the app repo.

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

Writing factories by hand for every table is the reason seed data rots. `envstack data infer` reads the live schema of each store (Postgres tables, foreign keys, enums and check constraints; recent Aerospike records; a service's OpenAPI file) and drafts a factory per table with types, references and plausible defaults. The agent or a person then trims it. `envstack data lint` flags a factory or a check that no longer matches the schema after a migration, which is when hand-written fixtures usually break silently.

## Checks

Seeding and checking are two sides of the same thing: write the data, then read back what the system did with it. Instead of a query language of its own, Envstack lets each check use its store's own words, and shares only the part that is the same everywhere: what is expected.

```yaml
# envstack/checks/campaign.yaml
campaign_by_id:
  postgres: console
  sql: SELECT id, status, version, platforms FROM campaigns WHERE id = :id

sync_rows:
  postgres: console
  sql: |
    SELECT platform, status FROM campaign_sync
    WHERE campaign_id = :id ORDER BY platform

events_for_campaign:
  pulsar: console/campaign-events
  match: { campaign_id: "${id}" }          # JSON fields in the message body

cached_budget:
  aerospike: { namespace: test, set: budgets, key: "${id}" }

platform_calls:
  wiremock: platforms
  match: { urlPath: "/social/campaigns", bodyPatterns: [{ matchesJsonPath: "$[?(@.campaign_id == '${id}')]" }] }
```

- **Native reads.** SQL with named parameters for Postgres, key lookups and scans for Aerospike, keys and patterns for Redis, JSON field matches on Pulsar messages, and WireMock's own request matching for recorded requests. Nothing new to learn, and nothing an agent has to translate.
- **One expectation layer.** Every check returns rows (or messages, or requests) as JSON, and the same expectations apply to all of them: `--expect` (a partial match, with a diff on failure), `--count N`, `--exists` and `--eventually 10s` for things that arrive late, like messages and async writes.
- **Read-only.** Postgres checks run in a read-only transaction; the other stores use only read calls. A check can never change the data it checks.
- **Named and reusable.** Checks live next to factories and datasets, so a test plan, a debugging agent and a person at a terminal all ask the same question the same way: `envstack check sync_rows --param id=X --count 2`.

## Proofstack integration

Envstack and Proofstack live in one repo but stay separate tools with separate CLIs, joined by small, written contracts. Each works without the other.

- **Plans say what they need.** A Proofstack plan declares `requires`: the stack, the services under test, any modes that differ from the defaults, the dataset and the surfaces it uses (see Profiles, modes and service config). `proofstack run` calls `envstack ensure` with that block once per distinct environment in the plan, which works out the rest of the environment, brings up whatever is not already in that shape, resets to the dataset and returns the vars. If Envstack is not installed, Proofstack says so and runs against whatever `--vars` it was given, as today.
- **Seed and data steps in plans.** Proofstack gets two step kinds backed by the Envstack CLI: `seed` (make records with factories or load a dataset inside a scenario) and `data` (run a named check with an expectation). That turns a requirement like "When a draft is submitted, the system shall mark each platform pending and publish a campaign event within 10 seconds" into four steps: `seed` an advertiser with an open draft, submit it with Hurl, `data` check `sync_rows`, then `data` check `events_for_campaign` with `eventually: 10s`. HONEY-180 (SQL checks in Proofstack) is the same idea for Postgres only; whether the `data` step replaces it is a decision for Justin.
- **Evidence says what it ran against.** Every Proofstack run records an `environment` block in its Run IR: the stack name, instance, every part with its mode, image digests of the dependencies, the git commit of the services, the health report at the start of the run, and the dataset name with a hash of its factories. The evidence page shows it, so two runs on different data or different images can be told apart.
- **Vars and tools.** `outputs` and dataset `outputs` become the vars file that `proofstack run --vars` reads, and pinned tools come through `envstack exec`, which is how a plan runs locally with the same Hurl as CI (HONEY-181).
- **One loop for an agent.** `envstack up` → `proofstack run` → evidence page → `envstack reset` → next plan, with `stack-debug` when anything fails. CI runs the same commands.

## Agent skills

Shipped in the same Claude Code plugin as Proofstack's skills. The skills stay thin because the CLI explains itself:

- **stack-up:** bring the stack up, read the report, fix what the report points at, and confirm every surface is healthy before any test runs.
- **stack-debug:** when a check fails, read the failing part's logs, find the cause, fix it in the repo, the compose file or the stack file, and try again with a cap.
- **stack-init:** draft an `envstack.yaml` for a new repo with `envstack init`, then lint it and bring it up once.
- **stack-data:** draft factories with `data infer`, trim them, build the datasets a set of requirements needs, and write the named checks.

## Repo layout

Envstack is part of the Proofstack repo, in its own folders. Only the new paths are shown:

```
cmd/envstack/                the CLI
envstack/stackfile/          parse, validate, resolve ${...}, start order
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
envstack/check/              named checks, native reads, the expectation layer
schema/envstack/             stack.v1, report.v1, factory.v1, dataset.v1, check.v1 JSON Schemas
agents/claude-code/          the same plugin, plus stack-up, stack-debug, stack-init and stack-data
examples/envstack/           small stacks, including kitchen-sink (every store at once)
docs/envstack/               this design, and later the CLI reference
```

One Go module and one release: GoReleaser builds both binaries for macOS and Linux (Windows is out for Envstack v0.1). Nothing under `cmd/proofstack/`, `core/` or `formats/` imports `envstack/`, and a CI check enforces it, so Proofstack keeps building and running without Docker. Proofstack reaches Envstack only through the `envstack` command and the contracts under Proofstack integration.

## How we keep it honest

- **The kitchen-sink stack:** a compose file with Postgres, Pulsar, Aerospike, Redis and WireMock, two small Go services that use all of them, a surface check that writes through one and reads back through the other, and a dataset whose factories touch every store. It runs on every PR.
- **Store conformance:** every store adapter inserts, clears, reports its schema and answers checks with every expectation the same way, in CI.
- **Same seed, same data:** loading a dataset twice with the same seed gives identical rows; a golden test guards it. Resetting from the Postgres templates gives the same rows as a fresh load.
- **Cloud sandbox as a test bed:** CI on GitHub's runners covers Docker that is already running; a scripted run in a cloud sandbox covers starting the daemon and the proxy certificate.
- **Ad Tracer as the real user:** once M1 lands, Ad Tracer runs healthy from a cloud sandbox with Envstack; once M7 lands, its E2E job switches to Envstack and its plans keep passing.
- **Proofstack on itself:** every ticket in the Envstack Linear project carries EARS requirements, and its plan and evidence pages get attached once the CLI can run them.

## Milestones

| | Milestone | Done when |
|---|---|---|
| M0 | Design and skeleton | This doc merged, CLI skeleton with `--json` and exit codes, stack file schema, CI. |
| M1 | Compose and host services | Stack file over a compose file, Docker bootstrap and proxy certificate, `compose up --wait` for dependencies, Go services built and run on the host, `up`, `down`, `status`, `logs`; Ad Tracer healthy in a cloud sandbox. |
| M2 | Health report | Readiness and surface checks, the JSON report with first-failure diagnosis and fixes, `health`, `restart`. |
| M3 | Profiles, modes and service config | Modes per part (real, mock with WireMock, stub), profiles, the environment worked out from a plan's `requires`, generated config files with `config show`, `plan`; Ad Tracer runs as console-only and integration-only. |
| M4 | Instances and reset | A Compose project per instance, `--ports auto`, locks, reset points with Postgres templates, `reset`. |
| M5 | Data: stores, factories and datasets | Store adapters, factories with traits, refs, sequences, seeded fake data and `also`, datasets with outputs, `data load/make/snapshot/restore`, `data infer` from Postgres, the kitchen-sink stack and store conformance; Ad Tracer's console seeded from factories. |
| M6 | Checks | Named checks with native reads for every store, the expectation layer, `check`, `data lint`. |
| M7 | Proofstack integration | Vars, pinned tools and `exec`; `ensure` for plans that declare `requires`; `seed` and `data` steps in Proofstack; `environment` in evidence; Ad Tracer's E2E job runs on Envstack. |
| M8 | Skills and v0.1.0 | `init`, `guide`, `lint`, `mcp`, the four skills tried end to end, release pipeline. |
| Later | Run without Docker | Dependencies as plain local processes for machines with no Docker at all. Only if a real machine needs it. |
| Later | Store plugins | A JSON-over-stdin protocol for stores Envstack doesn't ship, with the same conformance suite. |

## What changed in this pass

Justin asked for a deeper look on Dec 14. Testing in the cloud sandbox showed the Docker daemon can be started there, which removed the main reason for a native driver. So this pass:

- **Uses Compose** for every dependency, through the repo's own compose file, instead of Envstack's own recipes and two drivers.
- **Runs the repo's Go services on the host**, which is faster to build and restart and avoids the proxy certificate inside image builds.
- **Resets with Postgres template databases** instead of tagging every row with a run id.
- **Uses each store's own queries** for checks, with one shared expectation layer, instead of a query language that compiles to every store.
- **Cuts** the native driver, fetched server binaries, recipes, the recipe plugin protocol and the cross-store query language. Running without Docker and store plugins move to Later.

The cost: Envstack needs Docker wherever it runs, which on a Mac means Docker Desktop, OrbStack or Colima.

### Added after the third pass: profiles, modes and the plan

Justin added two things on Dec 14. His work repos keep connection details in a config folder with a `local.yaml`, and a test often needs only part of the system: one service alone, or two services with external APIs mocked and unused stores stubbed. And the environment should come from the Proofstack plan, so Envstack knows exactly what a test needs. That became Profiles, modes and service config, milestone M3, with the later milestones moved down one. Because the plan format is now shared, Justin also agreed to move Envstack into the Proofstack repo, as its own folder and command, and its tickets into the Proofstack Linear project.

## Open design questions

1. **Stack file shape.** This doc proposes `envstack.yaml` beside the repo's compose file, which Envstack reads but never changes. The other way is for Envstack to generate the compose file from its own stack file, which is one file to learn but takes the compose file away from people who already use it.
2. **Services on the host or in Compose too.** Host processes are proposed for speed. A repo that wants its services in containers can list them as dependencies instead, at the cost of image builds.
3. **Factories in YAML or in code?** YAML keeps them readable for agents and lets one file serve any language. The cost is that complex generators need an escape hatch: the proposal is a `fn:` field that calls a small script. Go or TypeScript factory code is the other way.
4. **Direct writes or the API by default?** `via: store` is fast and can build states the API can't reach; `via: api` runs the real rules. The proposal is store by default and API per factory, with `lint` warning when a store-made record breaks a rule the schema can see.
5. **What a stub may be.** The proposal allows a config switch (`set`), a TCP listener that accepts and logs, and an HTTP listener that answers 200. A TCP stub can't answer a real protocol, so a client that sends a request at startup will fail on it; the switch is the safer choice wherever the service has one.
6. **When a plan's scenarios disagree.** The proposal groups scenarios by environment and brings the stack to each shape in turn. The other way is to run the union of what every scenario needs once, which is faster but tests less precisely.
7. **UI builds:** build once on `up` and serve the files from the Go service (Ad Tracer's plan), or run a dev server with hot reload. v0.1 builds once; a dev mode can follow.

## Name

**Envstack**, picked by Justin on Dec 14: the environment stack that sits beside Proofstack. Other ideas on the way: Rigstack and Proofbench. Not yet checked against npm or trademarks.

## Decisions for you

1. ~~Name~~ **Decided Dec 14:** Envstack.
1a. ~~Own repo or Proofstack's~~ **Decided Dec 14:** in the Proofstack repo, as its own folder and command, because the plan format is now shared.
2. ~~Build on Compose or our own drivers~~ **Decided Dec 14:** lean on Compose.
3. Stack file: `envstack.yaml` beside the compose file (proposed), or Envstack generates the compose file.
4. Whether HONEY-180 (SQL checks in Proofstack) becomes the `data` step backed by Envstack, so one check works for every store, or stays a Postgres-only `sql` step inside Proofstack.
5. Factories in YAML (proposed) or in code.
6. Whether HONEY-181 moves into this project now or stays in Proofstack.

# Proofstack

**Agents that write code should prove it works.** Proofstack turns a ticket's requirements into a test plan, the plan into real tests, and the run into an evidence page a reviewer can check in a minute, linked from the ticket and the PR. Its companion, **Envstack**, brings up the real system those tests run against, healthy and seeded, with one command.

![Proofstack in a terminal: read a spec, write the tests, render the plan, run them and publish the pages](docs/proofstack.gif)

- **Every requirement traced:** each test step points back to the requirement it proves, and `proofstack coverage` names any requirement with no proof.
- **Evidence, not "tests passed":** every step's request and response (formatted JSON), the SQL rows it checked, the Go code it ran and a recording of the browser, on one static page with a link that never changes.
- **Any spec format to any test format:** EARS or Gherkin in, Hurl, curl, Playwright or a plugin out, through one shared model.
- **Built for agents first:** every command answers in one JSON document with a `fix` hint on errors, `proofstack status` says what to run next, and `proofstack mcp` serves it all as MCP tools.

## How a ticket flows

1. **Scope to requirements.** A conversation or scope doc becomes a ticket with requirements in EARS ("When X, the system shall Y") or Gherkin.
2. **Requirements to a plan.** The agent writes a test plan in one shared model, Plan IR, and a person reviews it as a page before anything runs.
3. **Plan to tests.** A back end writes native tests from the plan: Hurl or curl for APIs, Playwright for the browser, SQL checks for the database.
4. **A healthy stack.** `envstack up` starts what the plan needs and proves it healthy.
5. **Run to evidence.** `proofstack run` runs the tests and writes the evidence page; CI publishes it to the repo's GitHub Pages site with no secrets, comments on the PR and links it from the Linear ticket.
6. **Merge on proof.** A PR merges once CI, a separate review and its Proofstack plans all pass.

## Quick start

Build both commands with Go 1.25 or newer (release archives come with the first tagged release):

```sh
go install github.com/JustinTurkaly/proofstack/cmd/proofstack@latest
go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest
```

Hurl tests need [Hurl](https://hurl.dev); curl tests need bash, curl and jq. On a new machine, `envstack doctor` checks all of these, plus Docker, Go, the env vars a stack file needs and its fixed ports, each with a fix:

```sh
envstack doctor                  # in a repo with envstack.yaml; exits 1 if anything up needs is missing
```

Then, from the repo root (everything lands in `out/`, which git ignores):

```sh
go run ./examples/mockapi &                                          # the fake API the example tests hit (port 8099)
proofstack spec read examples/campaign-sync/spec.md                  # requirements as Spec IR
proofstack emit -o out/tests examples/campaign-sync/ir/plan.json     # the plan as Hurl files
proofstack emit --to curl --source-only -o out/curl examples/campaign-sync/ir/plan.json   # the plan alone; its curl scripts are made at each run
proofstack plan -o out/plan.html out/tests                           # a plan page to review
proofstack run --vars examples/campaign-sync/vars.env --html out/evidence.html out/tests   # evidence for the ticket
proofstack publish --site out/site out/plan.html out/evidence.html   # a static site with stable links
```

Open `out/evidence.html` in a browser. Every command is in [docs/cli.md](docs/cli.md).

## Formats

Every format meets in the middle, so any spec format works with any test format:

| | Formats |
|---|---|
| Specs | EARS Markdown, Gherkin `.feature` |
| Tests | Hurl, bash with curl and jq, Xcode UI tests, Playwright (plugin), any `proofstack-NAME` plugin (a Python one is in `examples/plugins/pyhttp`) |
| Results in | Proofstack runs, and JUnit XML from any other tool |

The [published site](https://proofstack-ba2.pages.dev/formats/) has a page for each pair, built from `examples/campaign-sync` by `tools/docsite`, and every merge to main updates it.

## What the evidence shows

- **Every step in full:** the request, the response with JSON formatted and highlighted, and expected against actual on a failure. Secrets are masked everywhere.
- **Database checks:** a `sql` step asserts on Postgres after a request (did the row land, did the sync rows get written) and shows the rows it read.
- **Data steps for every store:** a `data` step reads Redis, Aerospike, Pulsar or WireMock's request log after a test, read-only, and asserts on what it finds with the same checks as a `sql` step.
- **Rows checks and waiting:** `sql` and `data` steps share `rows` checks (match some row field by field, exists, absent, count, narrowed by `where`), and `eventually` reads again until the data lands or the time runs out.
- **Live connections:** a `live` step connects named WebSocket clients (Phoenix channels included), sends messages, and checks who heard what and in what order. The evidence page shows a lane for each client.
- **Calls:** live clients can join a LiveKit call as people or agents. Each plays its own test tone, so a plan proves who heard whom, and that captions arrive in order. How it sounds still needs a person.
- **Speed limits:** a `speed` step measures a request, a command, a start-up or a live message over and over, and fails when a limit such as the 95th percentile is broken. Each limit is judged on the middle of three rounds, so a busy CI machine doesn't fail a plan by itself.
- **Native app screens:** an `app` step is a step of a Mac or iPhone app's own Xcode UI test. The test records what each step saw, a Mac saves the results, and any machine holds them to the plan. The evidence page shows each step's screen, with what was expected beside what the app showed.
- **Store plugins:** any other store plugs in as `envstack-store-NAME` on PATH, speaking JSON on stdin and stdout. Envstack inserts, clears and describes through it, a data step reads through it, and `envstack conformance store NAME` runs the suite every store passes. See [docs/store-plugins.md](docs/store-plugins.md).
- **Go replay:** `run --replay` records the Go code each request ran under Delve, so a reviewer can step through it line by line with the values, debugger style, and jump to the line in an editor or on GitHub ([docs/replay/design.md](docs/replay/design.md)).
- **Recordings:** `run --record gif` films browser plans one clip per scenario, with a moving cursor, and films a walkthrough of the evidence page for API plans.
- **Every screen on one page:** `gallery` puts a folder of pictures on one page, grouped by screen with filters. With `--before` it holds each against an older one with Playwright's own picture check, and shows only what changed: before, after and the difference.
- **Your look:** pick the dark default, a light page that prints cleanly or a compact one when you set the repo up (`proofstack style use light`), copy one into the repo to edit (`proofstack style eject`), or add a preset pinned by its checksum. The choice is committed in `proofstack.config.json`, so CI and teammates render the same pages, and `--style` changes it for one page or one publish. See [the styles side by side](https://proofstack-ba2.pages.dev/styles/) and [Page styles](docs/cli.md#page-styles).
- **Shared setup and a feature map:** setup blocks are written once and reused across plans, and a `features/` folder maps each user-facing feature to its requirements, so `coverage --features` finds features with no proof.

Open a step to read its checks and the response it got back:

![The evidence page: open a step to see its checks passed and the JSON response, highlighted](docs/showcase/evidence-steps.gif)

Press Replay to step through the Go code a request ran, with the values at each line:

![Go replay on the evidence page: step through the handler, into the validate call and back out](docs/showcase/go-replay.gif)

Open a database check to see its query, its checks and the rows it read, then run it again on the page:

![A database check on the evidence page: open the step to see the query and the row it read, then press Run query](docs/showcase/sql-checks.gif)

These clips are filmed by Proofstack itself: the plan in `examples/showcase` clicks through real evidence pages with `run --record gif`, checking each page as it goes.

## Envstack

Envstack starts a repo's running environment from one stack file and proves it healthy, so an agent can test against the real thing.

![Envstack in a terminal: bring up Redis, a seed step and a Go service, check them all, then stop them](docs/envstack.gif)

- **One command up:** `envstack up` starts the dependencies with Compose (Postgres, Redis, Pulsar, Aerospike, WireMock mocks) and the services on the host, and waits for real readiness, not "container started".
- **A health report an agent can act on:** short when healthy; when not, it names the first thing that failed, what came back and how to fix it. `health` checks again and `restart NAME` rebuilds one service.
- **No compose file needed:** a repo without one names each dependency by preset (postgres, redis, pulsar, aerospike, wiremock) or image, and `envstack up` writes `compose.envstack.yaml` from it. `envstack compose show|write|eject` prints it, writes it, or hands it to the repo; a hand-edited file is never written over.
- **Setup check:** `envstack doctor` checks a new machine before the first `up`: Docker and Compose, Go, Hurl, curl, jq, Node, Proofstack, the secrets the stack file reads from the environment and its fixed ports, each with a pass, warn or fail and a fix.
- **Ready when a session opens:** `envstack hook session-start` runs the doctor's checks, keeps the stack when it's up and healthy or starts it, and prints a short summary for the session; it never fails the session. The Claude Code plugin ships it as a SessionStart hook, and `envstack init` (or `envstack hook install`) adds it to the repo's `.claude/settings.json`. `ENVSTACK_SESSION_START=off` turns it off; `=doctor` runs the checks only.
- **A first stack file, drafted:** `envstack init` reads the repo's compose file, `cmd/` folders, config and `.env` files and drafts `envstack.yaml` (with no compose file, its dependencies come from presets and Envstack writes the compose file), listing what it found, guessed and couldn't settle. `envstack lint` names what will likely break, `envstack guide` is the loop in under 30 lines, and `envstack mcp` serves every command to an agent as an MCP tool.
- **Real, mock or stub per part:** a profile or a plan's `requires` block picks what starts and how, and `envstack plan` shows why, starting nothing.
- **Config written for you:** each service gets its own config file pointing at what's running; the committed one never changes (`config show NAME --diff`).
- **Side by side:** `--ports auto` gives every part a free port, so parallel agents don't collide.
- **No Docker needed:** give a dependency a `native:` block and `--driver native` (or `auto`, when no Docker daemon answers) runs it as a local process, with its data and log under `.envstack/`. `recipe: postgres` (or `redis`, `pulsar`, `wiremock`) is a whole native block: Envstack finds the server on the system or fetches its official release once, checked against a pinned checksum.
- **Fast resets and data:** `envstack reset` puts every store back to the point saved once the stack was healthy, with no restart; `data snapshot`, `data restore`, `data insert` and `data schema` work the same way across stores.
- **Seed data:** factories and datasets in YAML make records in every store; `data infer` drafts factories from the live schemas and `data lint` checks them.
- **Proofstack's partner:** a plan that declares `requires` is brought up by `proofstack run` itself, through `envstack ensure`, and gets the stack's outputs as variables. `envstack exec -- proofstack run ...` does the same for any plan, with pinned tools such as Hurl first on `PATH`.
- **Evidence of the environment:** the run's record and evidence page say what it ran against: each part and its mode, the images, the services' commit, the dataset and seed, the health at the start, and any part whose health changed during the run.

Coming next: the seed step in plans, the environment on the evidence page, and a generated Compose file. The design and milestones are in [docs/envstack/design.md](docs/envstack/design.md).

## For agents

Every command of both tools takes `--json` and prints one JSON document: the answer, or an error with a `fix` hint. Exit codes are 0 ok, 1 tests failed (or the stack is unhealthy), 2 bad input and 3 a tool is missing. `proofstack --json status DIR` says where the loop stands and the next command to run, so an agent that lost its context picks up from one call.

`proofstack explain` and `envstack explain` list everything each tool can do, by area, each with the command that does it (`explain TOPIC` narrows it, such as `proofstack explain replay`). `proofstack guide` and `envstack guide` print the loop and its rules, `proofstack lint` checks a test folder before review, and `proofstack mcp` serves the CLI as MCP tools. The repo is also a Claude Code plugin with scope, plan, verify, features and review skills for Proofstack, stack-onboard, stack-up, stack-debug and stack-data skills for Envstack, and an explain skill that lists what both can do:

```sh
/plugin marketplace add JustinTurkaly/proofstack
/plugin install proofstack@proofstack
```

At a terminal both tools print in color, with a spinner while they wait. Piped output, `--json` and CI logs stay plain, `NO_COLOR` turns color off and `FORCE_COLOR` turns it on.

## Docs

- [docs/cli.md](docs/cli.md): every command, the plan and evidence pages, writing `.hurl` files, conformance
- [docs/design.md](docs/design.md): the design and the models
- [docs/plugins.md](docs/plugins.md): adding a test format
- [docs/publishing.md](docs/publishing.md): sharing the pages on GitHub Pages (each PR, privately, on Enterprise Cloud) or Cloudflare Pages
- [docs/releasing.md](docs/releasing.md): cutting a release
- [docs/replay/design.md](docs/replay/design.md): execution replay, stepping through the Go code a plan step ran (one service now, the chain through Pulsar later)
- [docs/envstack/design.md](docs/envstack/design.md): Envstack's design and milestones

## Layout

```
cmd/proofstack/          the Proofstack CLI
cmd/envstack/            the Envstack CLI
envstack/                Envstack: stack files, Compose, health checks, stores, reset points
core/term/               the terminal theme: colors and spinners, plain when piped or NO_COLOR
core/spec/ core/plan/ core/run/   the three models and their checks
core/backend/            the interface every test format implements: caps, emit, read, run
core/render/             plan, evidence and index pages (embedded templates)
core/publish/            static site layout: ticket folders, stable links, index pages
conformance/             kitchen-sink plan, mock API and expected results every back end must match
schema/                  JSON Schemas for the models, and the validator
formats/spec/ears/       EARS front end: Markdown to Spec IR and back
formats/spec/gherkin/    Gherkin front end: .feature files to Spec IR and back (official Cucumber parser)
formats/test/hurl/       Hurl back end: emit, parse and run
formats/test/curl/       curl back end: bash scripts with an embedded runtime (proofstack.sh)
formats/test/junit/      JUnit XML reports read into Run IR
formats/test/plugin/     outside test formats: proofstack-NAME executables on PATH
adapters/playwright/     Playwright back end (TypeScript plugin): browser steps
examples/campaign-sync/  sample spec (spec.md, and spec.feature as Gherkin) and plan: 3 scenarios, 7 steps, as Hurl and in curl/
examples/sync-errors/    a feature taken through the skills end to end: spec, Plan IR, Hurl, approved
examples/mockapi/        fake API the sample plan runs against
agents/claude-code/      Claude Code plugin: scope, plan, verify, features, review and stack-* skills, and the MCP server config
.claude-plugin/          plugin marketplace entry
examples/plugins/pyhttp/ example plugin in Python: HTTP checks as Python scripts
examples/order-form/     browser plan for a made-up shop page, as Plan IR and as Playwright tests
examples/picture-gallery/ two sets of a made-up tea shop's screens, and the gallery that compares them
core/gallery/            the picture gallery and its page
examples/replay/         replay tested by Proofstack: a demo plan recorded under Delve, checked from the CLI and in Chromium
examples/replaydemo/     small order service the replay example records
core/replay/             replay: a Delve client, the recorder, matching requests to plan steps
docs/design.md           the design
docs/plugins.md          the plugin protocol
docs/publishing.md       sharing the pages on a static host (GitHub Pages, Cloudflare Pages)
docs/releasing.md        cutting a release: tag, draft release, checks
docs/cli.md              the full CLI reference
docs/proofstack.gif      the Proofstack terminal demo in this README
docs/envstack.gif        the Envstack terminal demo in this README
docs/showcase/           the evidence page clips in this README, filmed by examples/showcase
tools/docsite/           builds the site page for each spec format and test format pair
tools/gif/               records the CLIs with their colors and spinners and renders GIFs (its own Go module)
.goreleaser.yaml         release builds for macOS, Linux and Windows
```

## Development

CI runs gofmt, go vet, staticcheck, race tests, govulncheck, the example plans against the mock API with Hurl and with curl, Envstack's own plans against real stacks, the browser examples in Chromium with the Playwright adapter, and a snapshot release build of every platform. Proofstack tests itself: each feature has a plan under `examples/`, and its evidence publishes with the PR. The terminal GIFs are recorded from real runs by `tools/gif/record.sh` and `tools/gif/record-envstack.sh`; the evidence page clips are filmed by the Showcase workflow when a PR gets the `film-showcase` label. Releases are in [docs/releasing.md](docs/releasing.md). Every PR links its Linear ticket and attaches its evidence.

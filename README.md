# Proofstack

Proofstack lets an agent prove its own work. It turns requirements into a test plan, the plan into real tests, and the run into evidence pages a reviewer can read at a glance and link from a ticket or a PR.

![Proofstack in a terminal: read a spec, write the tests, render the plan, run it and publish the pages](docs/proofstack.gif)

## The loop

1. **Scope to requirements:** a conversation, scope and context become a ticket with requirements, in EARS or Gherkin.
2. **Requirements to a plan:** the agent writes a test plan in one shared model, Plan IR, and a person reviews it as a page.
3. **Plan to tests:** a back end writes native tests from the plan and runs them.
4. **Run to evidence:** the result becomes an evidence page, published next to the plan with a link that never changes.

Every format meets in the middle, so any spec format works with any test format:

| | Formats |
|---|---|
| Specs | EARS Markdown, Gherkin `.feature` |
| Tests | Hurl, bash with curl and jq, Playwright (plugin), any `proofstack-NAME` plugin |
| Results in | Proofstack runs, and JUnit XML from any other tool |

The [published site](https://proofstack-ba2.pages.dev/formats/) has a page for each pair, built from `examples/campaign-sync` by `tools/docsite`, and every merge to main updates it.

## Install

Download the archive for your platform from the [releases page](https://github.com/JustinTurkaly/proofstack/releases), check it against `checksums.txt`, and put `proofstack` on your `PATH`. Or build it with Go 1.25 or newer:

```sh
go install github.com/JustinTurkaly/proofstack/cmd/proofstack@latest
proofstack version
```

While the repo is private, `go install` needs `GOPRIVATE=github.com/JustinTurkaly` and git access to the repo. Running Hurl tests needs [Hurl](https://hurl.dev); curl tests need bash, curl and jq.

## Quick start

From the repo root, with Hurl installed (everything lands in `out/`, which git ignores):

```sh
go run ./examples/mockapi &                                          # the fake API the example tests hit (port 8099)
proofstack spec read examples/campaign-sync/spec.md                  # requirements as Spec IR
proofstack emit -o out/tests examples/campaign-sync/ir/plan.json     # the plan as Hurl files
proofstack plan -o out/plan.html out/tests                           # a plan page to review
proofstack run --vars examples/campaign-sync/vars.env --html out/evidence.html out/tests   # evidence for the ticket
proofstack publish --site out/site out/plan.html out/evidence.html   # a static site with stable links
```

Every command is in [docs/cli.md](docs/cli.md).

## For agents

Every command takes `--json` and prints one JSON document: the answer, or an error with a `fix` hint. Exit codes are 0 ok, 1 tests failed, 2 bad input and 3 a tool is missing. `proofstack --json status DIR` says where the loop stands and the next command to run, so an agent that lost its context picks up from one call.

`proofstack guide` prints the loop and its rules, `proofstack lint` checks a test folder before review, and `proofstack mcp` serves the CLI as MCP tools. The repo is also a Claude Code plugin with scope, plan, verify, features and review skills:

```sh
/plugin marketplace add JustinTurkaly/proofstack
/plugin install proofstack@proofstack
```

## Docs

- [docs/cli.md](docs/cli.md): every command, the plan and evidence pages, writing `.hurl` files, conformance
- [docs/design.md](docs/design.md): the design and the models
- [docs/plugins.md](docs/plugins.md): adding a test format
- [docs/publishing.md](docs/publishing.md): sharing the pages on GitHub Pages or Cloudflare Pages
- [docs/releasing.md](docs/releasing.md): cutting a release
- [docs/replay/design.md](docs/replay/design.md): execution replay, stepping through the Go code a plan step ran (`run --replay`, `replay show`; one service now, the chain through Pulsar later)
- [docs/envstack/design.md](docs/envstack/design.md): Envstack, the planned companion command that brings a system up healthy, with the right data, for a plan to run against (design only, nothing built yet)

## Layout

```
cmd/proofstack/          the CLI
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
agents/claude-code/      Claude Code plugin: scope, plan, verify, features and review skills, and the MCP server config
.claude-plugin/          plugin marketplace entry
examples/plugins/pyhttp/ example plugin in Python: HTTP checks as Python scripts
examples/order-form/     browser plan for a made-up shop page, as Plan IR and as Playwright tests
examples/replay/         replay tested by Proofstack: a demo plan recorded under Delve, checked from the CLI and in Chromium
examples/replaydemo/     small order service the replay example records
core/replay/             replay: a Delve client, the recorder, matching requests to plan steps
docs/design.md           the design
docs/plugins.md          the plugin protocol
docs/publishing.md       sharing the pages on a static host (GitHub Pages, Cloudflare Pages)
docs/releasing.md        cutting a release: tag, draft release, checks
docs/cli.md              the full CLI reference
docs/proofstack.gif      the terminal demo at the top of this README
tools/docsite/           builds the site page for each spec format and test format pair
tools/gif/               records the demo and renders it as a GIF (its own Go module)
.goreleaser.yaml         release builds for macOS, Linux and Windows
```

## Development

CI runs gofmt, go vet, staticcheck, race tests, govulncheck, the example plan against the mock API with Hurl and with curl, the browser example in Chromium with the Playwright adapter, and a snapshot release build of every platform. Releases are in [docs/releasing.md](docs/releasing.md). Every PR links its Linear ticket and attaches its evidence.

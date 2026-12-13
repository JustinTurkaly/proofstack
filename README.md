# Proofstack

Proofstack lets an agent prove its own work, in four layers:

1. **Scope to requirements:** turn a conversation, scope and context into a ticket with requirements (EARS first).
2. **Requirements to a plan:** the agent writes a test plan in one shared model (Plan IR).
3. **Plan to tests:** a back end writes native tests from the plan and runs them (Hurl and curl today).
4. **Runs to evidence:** plan and evidence pages a reviewer can read at a glance, posted to tickets and PRs.

The design is in [docs/design.md](docs/design.md). v0.1 ships EARS to Hurl. Today the CLI renders a folder of plain `.hurl` files as a readable plan page; the rest lands ticket by ticket.

## Install

Download the archive for your platform from the [releases page](https://github.com/JustinTurkaly/proofstack/releases), check it against `checksums.txt`, and put `proofstack` on your `PATH`. Or build it with Go 1.22 or newer:

```sh
go install github.com/JustinTurkaly/proofstack/cmd/proofstack@latest
proofstack version
```

While the repo is private, `go install` needs `GOPRIVATE=github.com/JustinTurkaly` and git access to the repo.

## Try it

```sh
# a fake API so the example tests have something to hit (port 8099)
go run ./examples/mockapi

# where the loop stands for a folder, and the next command to run
go run ./cmd/proofstack status examples/campaign-sync

# one requirement, scenario or step in full, with its latest result
go run ./cmd/proofstack show REQ-1 examples/campaign-sync
go run ./cmd/proofstack show SC-1.2 examples/campaign-sync

# write the plan as one self-contained, read-only HTML file
go run ./cmd/proofstack plan -o plan.html examples/campaign-sync

# browse the plan, open any step, press Run
go run ./cmd/proofstack serve examples/campaign-sync      # http://127.0.0.1:8088

# print the parsed plan as JSON
go run ./cmd/proofstack json examples/campaign-sync

# check Spec, Plan or Run IR files against their schemas (exit 2 on problems)
go run ./cmd/proofstack validate examples/campaign-sync/ir/*.json
go run ./cmd/proofstack schema plan

# read EARS requirements and scenarios from Markdown into Spec IR
# (--strict exits 2 if any line isn't clean EARS; each issue comes with a suggested rewrite)
go run ./cmd/proofstack spec read examples/campaign-sync/spec.md
go run ./cmd/proofstack --json spec read examples/campaign-sync/spec.md
# and write Spec IR back out as EARS Markdown
go run ./cmd/proofstack spec write examples/campaign-sync/ir/spec.json

# the same spec written as Gherkin reads into the same Spec IR
# (.feature files are read as Gherkin; a syntax error gives its line and column and exits 2)
go run ./cmd/proofstack spec read examples/campaign-sync/spec.feature
go run ./cmd/proofstack spec write --to gherkin examples/campaign-sync/ir/spec.json

# read the .hurl files into Plan IR, and write Plan IR back out as .hurl files
go run ./cmd/proofstack read examples/campaign-sync > plan.json
go run ./cmd/proofstack emit -o out plan.json

# run the tests and save the evidence as Run IR (secrets masked)
# (saved to examples/campaign-sync/.proofstack/run.json unless you pass -o)
# --html also writes the evidence page
go run ./cmd/proofstack run --html evidence.html examples/campaign-sync

# or write the evidence page later from a saved run
# (--plan adds the request each step sent)
go run ./cmd/proofstack evidence --plan examples/campaign-sync examples/campaign-sync/.proofstack/run.json

# the same plan as bash + curl + jq scripts, for a machine without Hurl
# (read refuses a script edited by hand: change the plan and emit again)
go run ./cmd/proofstack emit --to curl -o out/curl examples/campaign-sync/ir/plan.json
go run ./cmd/proofstack run --vars examples/campaign-sync/vars.env --html evidence-curl.html out/curl

# a JUnit XML report from any other tool becomes Run IR and an evidence page
go run ./cmd/proofstack run --html evidence.html results.xml

# is every requirement tested, and did it pass? exits 1 if anything is uncovered
go run ./cmd/proofstack coverage --run examples/campaign-sync/.proofstack/run.json examples/campaign-sync

# hold a back end to the conformance suite; exits 1 on any problem
go run ./cmd/proofstack conformance --format curl

# copy the pages into a static site folder, with a stable link for each and an index per ticket
go run ./cmd/proofstack publish --site site plan.html evidence.html
```

The evidence page is one HTML file with no scripts and nothing loaded from elsewhere, so it can be attached anywhere. It opens with every failing step, each linked, then shows each scenario with a mark on every step. A failed check reads "expected … Got …" beside the response that came back, a skipped step names the step that stopped it, and secret values show as `••••`.

In a `.feature` file each Rule is one requirement, and so is a Feature that has an id tag or no Rules. Tags give the ids: `@REQ-1` on a Rule, `@SC-1` on a Scenario (an id tag is a letter, a dash and a number). A scenario covers the Rule it sits in and a Feature that is a requirement, plus any requirement it names in a tag. A Scenario Outline becomes one scenario per example row (`SC-4.1`, `SC-4.2`, ...). A Rule written as an EARS sentence is read as EARS too, which is how `spec.feature` and `spec.md` give the same Spec IR.

Coverage joins the spec, the tests and the run by requirement id. It lists requirements that no scenario covers first, along with scenarios that have no steps and covered ids the spec doesn't have. The plan and evidence pages show the same gaps at the top whenever the folder has a spec.

Running a Hurl folder needs [Hurl](https://hurl.dev) on your `PATH`; a curl folder needs bash, curl and jq. Rendering and browsing need neither. Commands find a folder's format from its files (`.hurl` files, or `.sh` scripts beside `proofstack.sh`), so `read`, `run`, `status`, `coverage` and `plan` work on both. `serve` runs steps with Hurl, so it takes Hurl folders only.

A curl folder holds one script per scenario and a shared `proofstack.sh` runtime. Each step carries its Plan IR in a `# plan:` comment, which is how `read` gets the plan back exactly and how it spots a script someone edited.

### For agents

Every command takes `--json` (anywhere before `--`) and then prints exactly one JSON document on stdout: the answer, or `{"error": {"code", "message", "fix"}}`. Every error carries a `fix` hint. Exit codes are the same everywhere: 0 ok, 1 tests failed or errored, 2 bad input, 3 a tool is missing (Hurl, or bash, curl or jq). Running a command twice on the same files gives the same output.

- `status --json` gives the `stage` (`no_spec`, `spec_issues`, `no_plan`, `plan_not_approved`, `not_run`, `run_out_of_date`, `tests_failing`, `all_passing`), a one-line `summary`, and the `next` command to run. An agent that lost its context can pick the loop back up from that one call. A plan counts as approved when the `status` in `proofstack.json` starts with "Approved".
- `run --json` gives the summary and only the failing steps, each with what was expected and what came back.
- `show ID --json` gives one requirement (with the scenarios and steps that cover it), scenario or step, with its result in the latest run.

A typical session:

```sh
proofstack --json status tests/e2e/campaign-sync   # → "not_run", next: proofstack run tests/e2e/campaign-sync
proofstack --json run tests/e2e/campaign-sync      # → exit 1, SC-1.2: expected "COMPLETED", got "PENDING"
proofstack --json show SC-1.2 tests/e2e/campaign-sync
# ...the agent fixes the code...
proofstack --json run tests/e2e/campaign-sync      # → exit 0, all passed
```

Three commands exist for agents in particular:

- `proofstack guide` prints the loop (scope, plan, verify, share) and its rules in under 30 lines. An agent reads it once per session.
- `proofstack lint DIR` checks a test folder before review: ids that are missing or repeated, scenarios that cover no requirement or one the spec lacks, secret values in `proofstack.json` or `vars.env` and credential headers written into a test, and steps the chosen format can't run (`--to curl` checks another format too). Every finding comes with a fix, and errors exit 1.
- `proofstack mcp` serves the CLI as MCP tools over stdio. Each tool takes the command's flags as arguments and answers with the same JSON as `--json`.

The repo is also a Claude Code plugin marketplace. The plugin adds three skills, scope, plan and verify, which call only proofstack commands, and wires up `proofstack mcp`. It needs the `proofstack` binary on PATH:

```sh
/plugin marketplace add JustinTurkaly/proofstack
/plugin install proofstack@proofstack
```

`examples/sync-errors` was made by following those skills from a blank folder: requirements, then Plan IR, then Hurl, approval and a run against the mock API. Emitting an approved plan again keeps the approval when the tests come out the same, and drops it when they changed.

Variables come from `vars.env` (or `--vars FILE`), then the values in `proofstack.json`, then `PROOFSTACK_VAR_<name>` environment variables for the variables it lists, which is how CI passes secrets. Variables marked secret in `proofstack.json`, or named like a secret (`token`, `password`, `api_key` and so on), are passed with Hurl's `--secret` and replaced with `••••` everywhere in the report, as are tokens the tests capture.

### What the plan page shows

- One section per `.hurl` file (a scenario), one row per entry (a step).
- Each row: what the step does, method and path, what it expects, and what it saves for later steps.
- Open a row for the request in its own window, with JSON highlighting, Copy (the step as Hurl) and Run.
- Checks are written out in plain words: `state equals "QUEUED"`, `Location header is present`.
- After Run, each check gets a ✓ or ✕ with the value Hurl actually got, plus the response.

Run on step 3 runs steps 1 to 3 of that file, so values saved by earlier steps are set.

### How to write the .hurl files

Plain Hurl works. Comments make the page read better:

```hurl
# Happy path: create, sync and check the partner
#
# One-line summary of the scenario (optional).

# Create a sync job
POST {{base_url}}/v1/campaign-syncs
...
```

- The first comment block in a file is the scenario title, and an optional summary after a blank `#`.
- The comment right above a request is the step's name.
- `proofstack.json` next to the files sets the page title, ticket, status and a note, and lists the variables (`plan.json` still works).
- `# @scenario SC-1 covers=REQ-1` and `# @step SC-1.1 covers=REQ-1` lines set ids and the requirements a scenario or step covers. `proofstack emit` writes them; without them, ids are numbered.
- `vars.env` (or `.env.test`) holds `name=value` lines passed to Hurl. `base_url` is shown in the header.

### Sharing the pages

`proofstack publish` copies plan and evidence pages into a folder of plain files that any static host can serve. Each ticket gets its own folder. Every page version keeps its own file (`DEMO-142/plan-856b57211481.html`), and the newest plan and evidence are also copied to links that never change (`DEMO-142/plan.html`, `DEMO-142/evidence.html`), which is what goes on the ticket, the PR or the Slack thread. Each ticket folder has an index page listing its plans and runs, newest first, and the site has an index of tickets. Publishing the same page again changes nothing.

The ticket comes from the pages themselves (or `--ticket KEY`). With `--base-url` or `PROOFSTACK_SITE_URL`, the command prints full links. [docs/publishing.md](docs/publishing.md) covers hosting, including the GitHub Pages workflow in this repo.

### Conformance

Every back end says what it can do in its caps: step kinds, expect subjects, operators, types, captures, and features like `not` and retry. `proofstack conformance --format NAME` holds it to that. It takes a kitchen-sink plan that uses everything a back end might claim and keeps the scenarios the caps cover. It emits them, reads them back and checks the plan comes back the same. Then it runs them against a built-in mock API twice, once where every check should pass and once where every check should fail, and compares each step's status, tries, captures and actual values with the expected results. A claim passes only when a scenario that uses it held up, so a back end that claims more than it does fails and the problem names the claim. Hurl and curl both pass, and CI runs the suite on both.

### Plugins

Any test format can be added as a plugin: an executable on `PATH` named `proofstack-NAME` that answers `caps`, `emit`, `parse` and `run` with JSON. `proofstack formats` lists the formats it can see, built in or plugged in. A built-in wins over a plugin of the same name. [docs/plugins.md](docs/plugins.md) is the protocol, and `examples/plugins/pyhttp` is a small Python plugin that passes the conformance suite.

The Playwright back end is a plugin too, in [adapters/playwright](adapters/playwright). It writes browser steps as Playwright tests, reads edited tests back and runs them in Chromium. The plan page and the evidence page show each browser step as an action in words, such as "Click the Save button", and the evidence page shows a screenshot of the step that stopped a test. `examples/order-form` is a small plan for a made-up shop page that CI runs in a real browser.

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
agents/claude-code/      Claude Code plugin: scope, plan and verify skills, and the MCP server config
.claude-plugin/          plugin marketplace entry
examples/plugins/pyhttp/ example plugin in Python: HTTP checks as Python scripts
examples/order-form/     browser plan for a made-up shop page, as Plan IR and as Playwright tests
docs/design.md           the design
docs/plugins.md          the plugin protocol
docs/publishing.md       sharing the pages on a static host (GitHub Pages, Cloudflare Pages)
docs/releasing.md        cutting a release: tag, draft release, checks
.goreleaser.yaml         release builds for macOS, Linux and Windows
```

## Development

CI runs gofmt, go vet, staticcheck, race tests, govulncheck, the example plan against the mock API with Hurl and with curl, the browser example in Chromium with the Playwright adapter, and a snapshot release build of every platform. Releases are in [docs/releasing.md](docs/releasing.md). Every PR links its Linear ticket and attaches its evidence.

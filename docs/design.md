# Design: agent verification loop

Status: approved Dec 13, 2026 (rev 2: pluggable formats). Build tracked in Linear project Proofstack.

Name: **Proofstack** (CLI `proofstack`), picked Dec 13. See [Name](#name).

## What it is

A package that makes a coding agent prove its work the way a careful engineer would. Every change goes through the same loop:

1. **Scope:** a conversation, scope doc or ticket becomes written requirements.
2. **Plan:** the requirements become end-to-end tests. A person reviews the plan as a readable page and approves it.
3. **Build:** the agent implements the change and runs the tests until they pass.
4. **Evidence:** each run becomes a readable page. Links go on the ticket, the pull request and the chat thread.

The twist in this revision: **no format is baked in.** Requirements can be written in EARS, Gherkin (BDD) or later formats. Tests can be emitted and run as Hurl, Playwright, curl scripts, Node test files, or anything someone writes an adapter for. The review and evidence pages look the same whichever pair you pick.

### Goals

- Any supported spec format can drive any supported test format, as long as the test format can express the steps (an API spec can't become a UI-only test, and the tool says so).
- Adding a format is one adapter, not one converter per pair.
- A reviewer understands a plan or a run in under a minute, without reading the test language.
- Every page is a single static HTML file that works offline and can be hosted anywhere.
- Adapters can be written in any language, so a Playwright adapter can be TypeScript.

### Non-goals (for v0.x)

- Writing a test runner. Hurl, Playwright and friends run the tests.
- Making generated tests identical across formats. Each emitter writes idiomatic code for its tool.
- Hosting. Pages are files; GitHub Pages is the documented default.
- Talking to Linear, GitHub or Slack from the CLI. Agent skills do that with the tools the agent already has.

## Architecture

The core idea, borrowed from compilers, pandoc and protoc: **front ends, a shared middle, back ends.** Front ends read requirement formats into one model. Back ends turn one plan model into native test files, read them back, and run them. Everything in the middle (review pages, evidence, coverage, publishing) is written once.

```
  FRONT ENDS (spec)           MIDDLE (core, format-free)                 BACK ENDS (test formats)
  ─────────────────           ──────────────────────────                 ────────────────────────
  EARS markdown  ─┐                                                   ┌─► Hurl        emit · parse · run
  Gherkin .feature├─► Spec IR ──(agent: plan skill)──► Plan IR ───────┼─► Playwright  emit · parse · run
  Linear ticket* ─┘   requirements,                    scenarios,     ├─► curl/sh     emit · parse · run
                      scenarios in prose               typed steps    ├─► node:test   emit · parse · run
                                                           ▲          └─► JSON        (the Plan IR itself)
                                                           │ parse                    │ run
                                                       native files ◄─────── emit ────┘
                                                                                       ▼
                     plan page ◄── Plan IR       evidence page ◄── Run IR ◄── runner report
                     coverage  ◄── Spec IR + Plan IR + Run IR

  * Linear and other trackers are read by the agent skill, which writes EARS or Gherkin to disk first.
```

With N spec formats and M test formats this is N + M adapters, not N × M converters.

### The three models

All three are versioned JSON with JSON Schemas in `schema/`. Every object carries a stable `id`, so a requirement links to its scenarios, a scenario to its steps, and a step to its result.

**1. Spec IR** (`proofstack.spec/v1`): what should be true, still in words.

```json
{
  "schema": "proofstack.spec/v1",
  "source": {"format": "ears", "path": "specs/campaign-sync.md"},
  "requirements": [
    {"id": "REQ-2", "pattern": "event", "text": "When a sync is requested with a budget below zero, the API shall reject it with 422.",
     "parts": {"trigger": "a sync is requested with a budget below zero", "system": "the API", "response": "reject it with 422"}}
  ],
  "scenarios": [
    {"id": "SC-2", "title": "Invalid budget is rejected", "covers": ["REQ-2"],
     "given": ["an advertiser exists"], "when": ["I request a sync with budget -5"], "then": ["I get 422", "nothing is pushed"]}
  ]
}
```

EARS fills `requirements` (pattern is ubiquitous, event, state, unwanted or optional) and may leave scenarios empty. Gherkin fills `scenarios`, and each Rule becomes one requirement (so does a Feature with an id tag or no Rules). Tags carry the ids, and a Rule written as an EARS sentence is classified as EARS, so the same spec can be kept in either format. Both are fine.

**2. Plan IR** (`proofstack.plan/v1`): what the tests will do, typed enough to emit code from.

```json
{
  "schema": "proofstack.plan/v1",
  "target": {"base_url": "{{base_url}}"},
  "vars": [{"name": "base_url", "value": "http://localhost:8099"}, {"name": "api_token", "secret": true}],
  "scenarios": [{
    "id": "SC-2", "title": "Invalid budget is rejected", "covers": ["REQ-2"],
    "steps": [{
      "id": "SC-2.1", "kind": "http", "name": "Request a sync with a negative budget",
      "request": {"method": "POST", "url": "{{base_url}}/v1/campaign-syncs",
                  "headers": [{"name": "Authorization", "value": "Bearer {{api_token}}"}],
                  "body": {"json": {"advertiser_id": "{{advertiser_id}}", "budget": -5}}},
      "expect": [
        {"subject": "status", "op": "equals", "value": 422},
        {"subject": "json", "path": "$.error.field", "op": "equals", "value": "budget"}
      ],
      "capture": []
    }]
  }]
}
```

Vars and headers are lists, not maps, so their order is kept and a header can repeat. The full shapes are in `schema/plan.v1.json`, and `examples/campaign-sync/ir/` has one worked example of each model.

Step kinds are the heart of the design. v1 has four, plus `native`:

| Kind | Fields | Example |
|---|---|---|
| `http` | request, expect, capture, retry | Call an API and check the response |
| `ui` | action (`goto`, `click`, `fill`, `select`, `press`), target (role + name, or test id), expect | Click "Save" and see a toast |
| `cli` | command, args, env, expect (exit code, stdout, stderr) | Run a migration and check its output |
| `wait` | until (another step's expect), timeout, interval | Poll until the job is COMPLETED |
| `sql` | sql (connection, query, params, write), expect, capture, retry | Query Postgres and check the row the API wrote (added after v1, HONEY-180) |
| `live` | actions (`open`, `join`, `leave`, `send`, `play`, `close`, `drop`) on named clients, expect, capture | Two people join a room and both hear a message (added after v1, HONEY-327) |
| `speed` | one of request, command, start and message; samples, rounds, warmup; expect | 95 in 100 answers come within 200 ms (added after v1, HONEY-328) |
| `native` | format, code | Raw code for one back end (see below) |

`expect` uses one small vocabulary everywhere: a subject (`status`, `header`, `json`, `text`, `element`, `exit_code`, `stdout`, `stderr`, `duration`, and for `sql` steps `row_count`, `row` and `column`), an operator (`equals`, `contains`, `matches`, `exists`, `count`, `less_than`, `greater_than`, `at_least`, `at_most`, `starts_with`, `ends_with`, `is_type`, `is_empty`), and a value. A check a back end can't map keeps its original text with subject or op `native`. That vocabulary is what the pages put into plain words, so "expected 422, got 500" reads the same for every format.

A step that a format can't express in its typed fields can carry `native`: raw code for one specific back end. Emitters for other formats refuse it, and the page shows it as code. This is the escape hatch that keeps the model small.

**3. Run IR** (`proofstack.run/v1`): what happened. Plan hash, environment, commit, timings, and for each step: status (passed, failed, skipped, errored), tries, each expect with actual value, captured values, response or screenshot (size-capped, secrets masked), and attachments (Playwright traces, videos).

### Adapters

Built-in adapters are Go packages that implement two interfaces:

```go
// Front end: a requirements format.
type SpecFormat interface {
    Name() string                          // "ears", "gherkin"
    Detect(path string) bool               // claims a file by extension or content
    Read(paths []string) (*spec.Doc, error)
    Write(doc *spec.Doc, dir string) error // optional: lets the scope skill write any spec format
}

// Back end: a test format.
type TestFormat interface {
    Name() string                              // "hurl", "playwright", "curl", "nodetest"
    Caps() Caps                                // step kinds and expect subjects it supports
    Emit(p *plan.Plan, dir string) ([]File, error)
    Parse(dir string) (*plan.Plan, error)      // native files back to the Plan IR, for review pages
    Run(ctx context.Context, dir string, o RunOpts) (*run.Report, error)
}
```

As built (HONEY-116), the back-end interface is `core/backend.Backend`: `Name`, `Caps`, `Emit(plan) ([]File, []Gap)`, `Read(dir)` and `Run(ctx, dir, vars)`. `Caps` lists kinds, subjects, ops, types, captures and features (`not`, `retry`), and `plan.Uses(scenario)` lists the claims a scenario needs, so the two can be compared.

Nothing is silently dropped: each emitter reports what it can't write as gaps by scenario and step ("SC-4.1: Hurl only runs HTTP requests, so a ui step can't be written"). Today the conformance suite is what compares `Caps` with what a plan uses; checking a plan against the target's `Caps` before emitting is still to do.

Outside adapters use the protoc pattern: an executable on PATH named `proofstack-<format>` that speaks JSON on stdin and stdout, with subcommands `caps`, `emit`, `parse`, `run`. A TypeScript Playwright adapter or a Python pytest adapter is then just a small npm or pip package. Built-ins and outside adapters go through the same conformance test (below), so they're held to the same bar.

As built (HONEY-117): `formats/test/plugin` speaks protocol 1, documented in [plugins.md](plugins.md). Every subcommand's answer is decoded strictly (unknown fields and extra documents are refused), a run's report must pass `run.Check`, file names must be plain, and exit 3 means a tool is missing. A built-in wins over a plugin of the same name, and `proofstack formats` lists both and says which is used. `examples/plugins/pyhttp` passes the conformance suite with 8 claims.

As built (HONEY-118): `adapters/playwright` is the Playwright back end, a TypeScript plugin. It writes one spec per scenario and one `test.step` per plan step, named `ID: name`, with soft checks so a step reports every check before it fails. It reads specs back with a line parser that types only the lines it writes; anything else is kept as native code, so an edit is never lost. A small Playwright reporter records each step and its checks, and the run maps them back to plan steps by id, with the actual value each failed matcher saw and the failure screenshot attached to the step that stopped. The kitchen sink gained KS-13, a browser form on the mock, and the plan and evidence pages show `ui` steps as actions in words (`plan.UI.Describe`, `plan.DescribeElementCheck`). The plan page draws any scenario Hurl can't hold straight from the Plan IR. The evidence page puts a step's screenshot into the page, reading only pictures inside the test folder.

### Native files are the source of truth after generation

The flow is: the plan skill writes Plan IR → `proofstack emit` writes native files → from then on, people and agents edit the native files. Review pages are always built by **parsing the native files back** into the Plan IR, never from the JSON that produced them. That way the page shows what will actually run.

This makes `Parse` the most important method on a back end, and it sets how much each format can show:

| Format | Parse fidelity | How |
|---|---|---|
| Hurl | Full | Our own parser (already built in the prototype) |
| curl/sh | Exact | We emit a strict layout: one function per step, each with its Plan IR in a `# plan:` comment. Read re-emits and refuses a script edited by hand |
| node:test (mjs) | Medium | Emitted files use a small helper library whose calls are easy to read back; hand edits outside it show as code |
| Playwright | Medium | `test.step()` titles and `expect()` calls via the TypeScript AST; anything else shows as code |
| JSON | Full | It is the Plan IR |

Medium fidelity is fine: the page still shows scenarios and steps, and falls back to source for what it can't put into words.

### Runners and evidence

Each back end's `Run` turns its tool's own report into the Run IR:

- Hurl: `--report-json`.
- Playwright: the JSON reporter plus `test.step` results and trace files.
- node:test: the built-in `--test-reporter=junit` or a small custom reporter.
- curl/sh: the emitted script writes one JSON line per step through a shared runtime (`proofstack.sh`, bash + curl + jq) that the emitter writes beside the scripts.

A universal fallback reads **JUnit XML**, which nearly every runner can produce. It gives pass, fail and timing per test but not expected versus actual. A new format can start there and add detail later.

### Coverage

With ids flowing through all three models, `proofstack coverage` answers the reviewer's real question: is every requirement tested, and did those tests pass? Requirements with no scenario, scenarios with no steps, and covered ids the spec doesn't have are listed first, make the command exit 1, and show at the top of the plan and evidence pages. Failed requirements show on the evidence page's own failure list.

### Publishing

As built (HONEY-119): `proofstack publish` lays pages out as a static site in `core/publish`. Each page names itself in `<meta name="proofstack-*">` tags (kind, title, ticket, status, summary, commit), so publish never parses a page body. A ticket folder holds one file per page version, named by a hash of its content, copies of the newest plan and evidence at fixed names, a `pages.json` record in publish order, and an index page; the site root gets an index of tickets. Publishing the same bytes again finds the hash and changes nothing. Hosting stays outside the tool: `.github/workflows/pages.yml` deploys a site folder to GitHub Pages when run by hand, and docs/publishing.md covers other static hosts.

## CLI

| Command | Does |
|---|---|
| `proofstack spec read FILES --json` | Parse requirements in any spec format into Spec IR. |
| `proofstack emit PLAN.json --to hurl [-o DIR]` | Validate against the format's caps, write native test files. |
| `proofstack plan DIR [-o plan.html]` | Parse native tests (format detected), render the plan page. |
| `proofstack read DIR [--from hurl]` | Parse native tests back into Plan IR. |
| `proofstack run DIR [-o FILE] [--html evidence.html]` | Run with the right runner, save Run IR, optionally render evidence. Exit 0 passed, 1 tests failed or errored, 2 bad input, 3 runner missing. |
| `proofstack evidence RUN.json [--plan DIR] [-o FILE]` | Render evidence from saved Run IR as one HTML file with no scripts or outside files. `--plan` adds the request each step sent. |
| `proofstack coverage --spec S --plan DIR [--run R]` | Requirement coverage table. |
| `proofstack serve DIR` | Local page with Run buttons. |
| `proofstack publish --site DIR --ticket KEY FILES` | Copy pages to stable paths, update the ticket's index page. |
| `proofstack formats` | List spec and test formats, built-in and found on PATH, with their caps. |
| `proofstack status [DIR]` | Where the loop stands for this folder (stage, summary), and the next command to run. Reads the latest run from `DIR/.proofstack/run.json`, where `run` saves it by default. |
| `proofstack show ID [DIR]` | One requirement, scenario or step in full, with its latest result. |
| `proofstack schema NAME` / `proofstack guide` | Print a schema, or a short how-to for agents. |
| `proofstack mcp` | Serve the commands as MCP tools. |
| `proofstack lint DIR` | Conventions, missing ids, secrets in vars, caps gaps. |

### Built for agents first

The main user of the CLI is a coding agent; people mostly see the pages. So every command follows these rules:

- **JSON on request, everywhere.** `--json` on every command prints one JSON document on stdout, with logs on stderr. The shapes are the published schemas.
- **Errors that say how to fix them.** Each error is `{"error":{"code","message","fix"}}`, where `code` is the exit code and `fix` says what to do next, for example `{"error":{"code":2,"message":"no requirement, scenario or step \"SC-9\" in tests/e2e/campaign-sync","fix":"run proofstack status tests/e2e/campaign-sync to see the ids"}}`. Later versions add the file and line where there is one.
- **Small answers by default.** `proofstack run --json` returns a summary plus only the failing steps with expected and actual. `proofstack show SC-2.1` gives one step in full. An agent never has to read a 2,000-line report to find one failure.
- **The tool teaches itself.** `proofstack schema plan` prints the Plan IR schema, `proofstack formats --json` lists what each format supports, and `proofstack guide` prints a short how-to an agent can read on its first call. The skills stay thin because the CLI carries the knowledge.
- **The loop has a state.** `proofstack status --json` reads the folder and says where this change is: no spec, spec without plan, plan not approved, tests failing (with which), or all passing with evidence published. It also says the next command to run. An agent that lost its context can pick the loop back up from that one call.
- **Safe to repeat.** Commands are non-interactive and idempotent: emitting twice writes the same files, publishing twice doesn't duplicate pages. Exit codes are documented: 0 passed, 1 tests failed, 2 bad input, 3 tool missing.
- **Same commands over MCP.** `proofstack mcp` serves the same commands as MCP tools, for agents that prefer tools to a shell. One implementation, two front doors.

A typical agent session:

```sh
proofstack status --json                         # where are we? → "plan approved, no run yet"
proofstack run tests/e2e/campaign-sync --json     # → 2 failures, expected vs actual
# ...agent fixes the code...
proofstack run tests/e2e/campaign-sync --json     # → all passed, run.json written
proofstack publish --ticket DEMO-142 --json       # → URLs for the plan and evidence pages
```

## Agent skills

Shipped as a Claude Code plugin in the same repo. Each skill is mostly "when to call which command", since the CLI explains itself.

- **scope:** conversation or ticket → requirements in the project's chosen spec format (EARS by default), with open questions listed separately. Uses `SpecFormat.Write`, so one skill serves every spec format.
- **plan:** Spec IR + context (OpenAPI file, routes, existing tests) → Plan IR JSON, validated against the schema and the target's caps, then `proofstack emit` and `proofstack plan`, then post the plan link. Approval is a ticket label (`plan-approved` by default).
- **verify:** run, fix, rerun until green (with a cap), publish, post evidence links.

As built (HONEY-120): the plugin lives in `agents/claude-code/`, with the marketplace entry in `.claude-plugin/`. The skills call only `proofstack` commands; talking to Linear or GitHub stays with whatever tools the agent already has. Three commands back them: `guide` (the loop in under 30 lines), `lint` (ids, covers, secrets and format gaps, each with a fix) and `mcp` (every command as an MCP tool over stdio, answering with the same JSON as `--json`). Trying the loop end to end found one gap, now fixed: emitting a plan again dropped the approval in `proofstack.json`. Emit now keeps the note, and keeps the status only when every test file comes out unchanged. `examples/sync-errors` is that try, and CI replays it.

The agent writes the Plan IR, not native code. That keeps the agent's output checkable before anything runs, and keeps the native code consistent and parseable. When the agent needs something the model can't express, it uses a `native` step and the page shows it as code.

## Repo layout

```
cmd/proofstack/                  CLI
core/spec/  core/plan/  core/run/      the three models, validation, coverage
core/render/                   plan, evidence, index pages (embedded templates)
core/publish/                  site layout
formats/spec/ears/             EARS reader and writer
formats/spec/gherkin/          Gherkin via the official parser
formats/test/hurl/             emit, parse (prototype parser moves here), run
formats/test/curl/             emit, parse, run
formats/test/junit/            run-only fallback
plugin/                        stdin/stdout protocol for outside adapters
adapters/playwright/           TypeScript adapter, published to npm
schema/                        spec.v1, plan.v1, run.v1 JSON Schemas
conformance/                   the kitchen-sink plan, mock API, expected results
agents/claude-code/            Claude Code plugin: scope, plan, verify skills, MCP config
examples/                      one feature, expressed in every supported pair
docs/
```

## How we keep N + M formats honest

The risk in this design is that adapters drift and only one pair really works. The guard is a **conformance suite** that every back end must pass in CI:

1. A kitchen-sink Plan IR covering every step kind and expect operator the format's caps claim.
2. `emit` → files → `parse` must give back an equal Plan IR (round trip).
3. `run` against the bundled mock API, which has one endpoint per scenario and a mode that fails on purpose, must give the expected Run IR, including actual values on failures.

As built (HONEY-116): `proofstack conformance --format NAME` runs this. Scenarios that need a claim the caps don't make are skipped and named; a claim counts as confirmed only when a scenario using it passed the round trip and both runs, and any claim left unconfirmed fails the back end. On its first run the suite found four places Hurl and curl disagreed (a JSON body after a `[Query]` section read back as native, a one-line text body gaining a newline in Hurl, a text body losing its last newline in curl, and `count`/`is_empty` failures reporting different actual values); all four are fixed, and Hurl's emitter now refuses a multi-line text body that doesn't end in a newline, or has a line starting with three backticks, rather than change it. One-line text bodies are written with their backslashes and backticks escaped. Since HONEY-117 a `--format` that isn't built in is looked up as a plugin on PATH, so outside adapters take the same suite.

The examples folder holds one feature (campaign sync) written as EARS and as Gherkin, emitted to every back end. The docs site shows them side by side, which doubles as the release video's best shot.

## Quality bar for a release

- CI: `go vet`, `staticcheck`, race-enabled tests, golden tests for every page, the conformance suite for every built-in format, and the Playwright adapter's own tests.
- Releases with GoReleaser: macOS, Linux and Windows binaries, Homebrew tap, checksums. The Playwright adapter on npm with the same version.
- Semantic versioning. Schemas version separately and change only in a major version. Adapters declare which schema versions they speak.
- License (decision below), README with a 30-second GIF, docs site with the side-by-side examples and live plan and evidence pages.

As built (HONEY-121): `.goreleaser.yaml` builds six archives (macOS, Linux, Windows on amd64 and arm64) with checksums; a `v*` tag runs `.github/workflows/release.yml`, which opens a draft release for a person to publish, and CI's "Release dry run" builds a snapshot on every PR. `proofstack version` (and the `version` MCP tool) prints the build version, commit and the schema versions it speaks; the release notes list the same schemas, and a test keeps them in step. The Homebrew tap and npm package wait for the repo to go public. docs/releasing.md is the how-to. The docs site's `/formats/` section, built by `tools/docsite`, takes the campaign-sync spec in EARS and in Gherkin to Hurl, curl and the pyhttp plugin, and shows each pair's spec, generated tests, plan page and evidence page; it checks both specs read to the same Spec IR. `tools/gif` records real CLI runs and renders the README's GIF. The site deploys to Cloudflare Pages on every merge to main, with a preview per PR.

## Milestones

| | Milestone | Done when |
|---|---|---|
| M0 | Prototype | Plan page renders from real `.hurl` files. **Done.** |
| M1 | Core models | Spec, Plan and Run IR with schemas; Hurl back end (emit, parse, run); EARS front end; restructure; CI. |
| M2 | Evidence + coverage | Evidence page from Run IR, failing runs, masking, coverage table. |
| M3 | Second pair | Gherkin front end; curl back end; JUnit fallback; conformance suite runs on both back ends. Proves the middle holds. |
| M4 | Plugins + Playwright | stdin/stdout plugin protocol; Playwright adapter in TypeScript; `ui` steps on the pages. **Done.** |
| M5 | Publish + skills | Pages publishing, scope/plan/verify skills, tried end to end. |
| M6 | v0.1.0 | Release pipeline, side-by-side docs, release video, repo public. |

### Database checks (HONEY-180, built)

A `sql` step queries a database between other steps to prove what an API call wrote. `sql.connection` names a var that holds the connection string; the string comes only from the environment, a vars file or Envstack, and the plan check refuses a plan that writes it into the plan's own vars, because that would put it in the test files. Postgres is the only driver so far (`postgres://` or `postgresql://`, through pgx). Steps run in a read-only transaction unless `"write": true`, and a write without it fails with a message that says so. `params` bind `$1`, `$2` and so on, and can use captured vars like `{{campaign_id}}`.

Expect subjects are `row_count`, `row` (the row numbered by `row`, counted from 0, as a JSON object, or one cell of it when `column` is set) and `column` (every value in one column, as a list), with the same operators, `not` and retry as other steps. Captures take the same subjects, so a later step can use a value the database holds. Checks see each cell as its JSON value (a number stays a number, a jsonb column is an object), while Run IR keeps the query, params, columns and up to 50 rows as text, each cell up to 200 characters and NULL as `NULL`, masks columns with secret-looking names, and never holds the connection string or its password.

No test format runs SQL itself, so Proofstack does. For Hurl and curl, `proofstack run` splits a scenario at each `sql` step: the steps before it run in the back end, in their own folder under `.proofstack/segments`, then Proofstack runs the query, then the next steps run with every capture so far. Scenarios without a `sql` step run as before. The connection var is never passed to the back end. Hurl files keep a `sql` step as a comment block (`# @sql` … `# @end` holding the step as JSON), so a folder reads back to the same plan; curl scripts keep it in their `# plan:` line. Conformance scenario KS-15 holds both to this against a real Postgres when `PROOFSTACK_CONFORMANCE_DB` is set; without it, the claims only that scenario uses are listed as untested.

The evidence page shows the query, its params and the rows it returned, with each check as expected and got. It is static by default; a "Run query" button replays it with a short loading bar before the rows appear, for recorded walkthroughs (`label[data-proofstack="run-query"]`). Still to come: SQLite, plugin back ends, and the shared expectation layer for other stores (HONEY-209, HONEY-210).

### Live connections (HONEY-327, built)

A `live` step drives named WebSocket clients and checks what each was told. It reuses what `sql` and `data` steps set up: Proofstack runs it itself between the back end's segments (`plan.Own`), Hurl and curl files hold it as a comment block, and what came back is a list of rows. So a message is a record with a client, a direction, a topic, an event and a payload, and the checks are the ones every store already has, plus `in_order`. No new assertion language, and no new runner.

`core/live` holds a scenario's connections in a `Session`, which outlives a step: `sqlrun.Interleave` starts one per scenario and closes it at the end. Phoenix channels are a thin layer over it that turns the protocol's own messages into plain events (`joined`, `join_refused`, `left`), checked by hand against Phoenix 1.8 as well as the example's server.

Two choices keep these tests honest. The checks see every message since the scenario began, not since the last step, because a message that lands between two steps would otherwise be lost to a race. And a check that passes when nothing arrives needs `listen_ms`, because it would pass at once.

The evidence page shows each step's new messages in time order, a lane for each client. Not built: binary payloads, server-sent events and other subscription protocols (GraphQL, Socket.IO), which can be sent as plain JSON by hand.

### Speed limits (HONEY-328, built)

A `speed` step measures one thing many times and holds the numbers to limits with the ordinary operators. It takes one of four things: an HTTP request, a command, a program's start-up, or a message's trip between live clients, which reuses the scenario's open connections.

CI machines are shared, so the design is about noise. Samples run in rounds, and each limit is judged on the middle round's number: a machine that stalls for one round can't fail the step, and one lucky round can't pass it. The share of failed samples is of all the rounds, since a failure is not noise. Every round's number is kept, and the page says when rounds disagree. A step can't check a percentile its rounds are too small to show, can't retry, and fails when a sample fails unless a check says how many may.

What this can't do: make a shared runner as fast as a user's machine. A limit in CI catches something getting much slower. A promise about a user's own machine has to be measured on one like it. Load generation is out of scope (at most 50 at once).

### Native app screens (HONEY-329, built)

A native app can only be driven by its own UI tests, and those run only on a Mac. So the Mac does as little as possible: the test records, a script saves plain files, and reading, judging and drawing the page happen anywhere, and are tested on Linux from saved results.

An `app` step names its test. A Swift file in the test target gives the test `step` and `see`, which keep small JSON records and pictures as the test's own attachments. That way only two outputs of `xcresulttool` matter, the list of tests and the exported attachments, and a test that crashes still leaves what it saw until then. The plan holds what was seen to its checks, so a test can't quietly loosen one. A planned step with no record is an error, never a pass.

Why not generate the Swift: finding an element in someone's app needs their code, and the test is short once `step` and `see` exist. Why not a plugin: reading results needs nothing installed, and a built-in works in CI without another download.

Not built: hiding secrets in pictures, and mixing `app` steps with http or sql steps in one scenario, since the results are read after the test ran.

### Calls (HONEY-330, built)

A call is a live connection whose messages are sounds, so calls are not a new kind of step. A `live` client opened with `protocol: livekit` is a participant, `play` is its microphone, and what it noticed is a row like any other.

Joining a call takes a WebRTC stack and an audio codec, about 100 packages that nobody else needs. So a separate program does it, `prooflive-livekit`, in its own Go module, and Proofstack talks to it in lines of JSON (`docs/live-drivers.md`), as it does with format plugins. Another protocol would be another program. It isn't in the release archives yet.

Each participant plays a steady tone and names the tones it hears. A tone is easy to tell from silence, hiss, another person's tone or two people at once, survives the codec, and needs no recording to compare with. It proves the path from one microphone to another person's ears, and nothing about how a voice sounds, which the page says.

Not built: video, screen sharing, lost packets on purpose, and real speech.

### Next (planned, not started)

- **Recorded walkthroughs** (HONEY-179): `proofstack run --record` saves a GIF, video or screenshots of the run. The first part is built: for any plan it records a walkthrough of the evidence page that expands the key steps' requests, responses and the records they created, puts it in the evidence page, lists it in Run IR (`recordings`) and publishes it with the pages; the Cloudflare workflow shows it in the PR comment. The second part records the real product flow for plans with `ui` steps: the Playwright runtime screenshots the page after each step, with a caption and every secret value covered, and Proofstack makes one clip per scenario that holds key steps longer and ends on a failed one with what was expected and what came back. Each clip shows in its scenario on the evidence page and in the PR comment. Still to come: trying it on Ad Tracer's React UI (creating a campaign and then an ad group).
- **Envstack**: a second command in this repo that starts the environment a plan declares (real, mocked or stubbed parts, seed data, health checks) and hands Proofstack the vars, including the connection details for every store. It checks only health; checking the data after a test stays here, in Proofstack. Design in [envstack/design.md](envstack/design.md).
- **Execution replay** (HONEY-228): `proofstack run --replay` records each request a Go service handled by stepping it under Delve, and the evidence page walks through that code line by line for the step that sent it; then the same across services and Pulsar. rr was ruled out because GitHub's runners can't run it. Design in [replay/design.md](replay/design.md).

## Open design questions

1. ~~**Who writes Plan IR?**~~ **Decided Dec 13:** Plan IR first, as recommended. This doc says the agent, then emit. The alternative is the agent writing native tests directly and us only parsing. Emit-first gives consistent, checkable tests; native-first gives the agent more freedom. Emit-first is the recommendation, with `native` steps as the escape hatch.
2. **How far do UI steps go?** Role-and-name targets cover most cases. Comparing pictures is a command of its own, `proofstack gallery --before`, for a person to look at: a `ui` step still doesn't check how a page looks.
3. **One feature, many formats at once?** Allowing `--to hurl,playwright` on one plan is easy and makes a good demo; deciding which result "counts" is not. v1 runs one target per plan.
4. **mjs flavor:** plain `node:test` with `fetch`, or Vitest. `node:test` has no dependencies, so it's the default.

## Name

**Proofstack**, picked Dec 13. It reads as layers that build from an idea up to proof, and it doesn't mention Hurl, which is now one of several back ends. The CLI is `proofstack`, adapters are `proofstack-<format>`, and schemas are `proofstack.spec/v1`, `proofstack.plan/v1` and `proofstack.run/v1`.

Checked Dec 13: free on npm; on GitHub only small repos use it (the closest, a 2-star tool for security claim-to-evidence review). Trademarks not checked.

Ruled out along the way: Prove It (`searlsco/prove_it` is a Claude Code verification harness), Throughline, Specloop, Proofchain, ProofOS and Proofrail (same-space tools), Proverify Stack (one letter off ProVerif), and Showwork, Sworn, Polyspec, Blueproof and Proofworks (fine, but less of a platform feel).

## Decisions for you

1. ~~Name~~ **Decided Dec 13:** Proofstack.
2. ~~What v0.1 ships~~ **Decided Dec 13:** EARS to Hurl first. The second pair follows to prove the middle model.
3. **License:** MIT or Apache-2.0.
4. ~~Plan IR first or native first~~ **Decided Dec 13:** Plan IR first, with `native` steps as the escape hatch.
5. **When to go public:** at v0.1, or earlier once the second pair works.

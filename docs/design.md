# Design: agent verification loop

Status: draft for review · Dec 13, 2026

Working name in this doc: **showwork** (CLI `showwork`). See [Name](#name) for the other ideas. A rename is a find-and-replace.

## What it is

A package that makes a coding agent prove its work the way a careful engineer would. Every change goes through the same loop:

1. **Scope:** a conversation, a scope doc or a pile of context becomes a ticket with requirements in EARS format.
2. **Plan:** the requirements become end-to-end tests, written as `.hurl` files, one file per scenario. A person reviews the plan as a readable page and approves it.
3. **Build:** the agent implements the change and runs the tests until they pass.
4. **Evidence:** each run becomes a readable page. Links go on the ticket, the pull request and the chat thread.

The package is the glue for that loop: agent skills for steps 1, 2 and 4, a CLI that runs and renders, and pages people can open from a link.

### Goals

- A reviewer understands a plan or a run in under a minute, without reading Hurl.
- Every page is a single static HTML file that works offline and can be hosted anywhere.
- The CLI is one Go binary with no runtime dependencies besides `hurl` for running tests.
- The formats are versioned and documented, so other tools can read them.
- It works for any HTTP service, not one company's stack.

### Non-goals (for v0.x)

- Replacing Hurl or writing a test runner. Hurl runs the tests.
- Browser or UI testing. This is for APIs.
- Hosting. Pages are files; where they're hosted is the user's choice (GitHub Pages is the documented default).
- Talking to Linear, GitHub or Slack from the CLI. The agent skills do that through the tools the agent already has.

## How the parts fit

```
 conversation / scope doc
          │  skill: scope
          ▼
 ticket with EARS requirements (Linear, GitHub issue, or a markdown file)
          │  skill: plan
          ▼
 tests/e2e/<feature>/*.hurl  ──► showwork plan  ──► plan.html   (review + approve)
          │
          │  agent implements, then:
          ▼
 showwork run  (wraps hurl --test --report-json)  ──► run.json ──► evidence.html
          │
          ▼
 showwork publish  ──► site/<ticket>/plan-v3.html, run-48.html, index.html
          │  skill: verify posts the links
          ▼
 ticket comment · PR description · Slack thread
```

Requirement IDs travel with the tests as comments (`# req: REQ-2`). They're kept in the JSON for traceability and left off the pages, per your earlier call.

## Components

### 1. CLI (`cmd/showwork`)

One binary. Commands:

| Command | Does |
|---|---|
| `showwork plan DIR [-o plan.html] [--json]` | Parse the `.hurl` files and render the plan page (or print plan JSON). |
| `showwork run DIR [-o run.json] [--html evidence.html]` | Run every file with hurl, save the report as run JSON, optionally render evidence. Exit code matches hurl's. |
| `showwork evidence RUN.json [-o evidence.html]` | Render an evidence page from saved run JSON. |
| `showwork serve DIR` | Local server: plan page with Run buttons, live evidence after a run. |
| `showwork publish --site DIR --ticket KEY FILE...` | Copy pages into a site folder at stable paths, update the ticket's index page, print the URLs. |
| `showwork lint DIR` | Check the conventions below: every file titled, every step named, no secrets in vars. |
| `showwork version` | Version, commit, schema versions. |

Rules: no command needs network access except `run` (which calls the service under test). Output is deterministic, so rendered pages can be diffed and golden-tested.

### 2. Formats (`schema/`)

Two JSON documents, each with a `schema` field and a JSON Schema file in the repo:

- **Plan** (`showwork.plan/v1`): title, ticket, status, target, scenarios → steps → request, checks, captures, retry, requirement IDs, source text and line numbers.
- **Run** (`showwork.run/v1`): plan reference (hash of the .hurl files), environment, commit, started/finished, per step: status, duration, tries, each check with expected and actual, captured values, response body (size-capped, secrets masked), skipped steps.

Pages are rendered from these documents only. Anything else (a dashboard, a Slack bot) can read the same files.

### 3. Hurl parsing (`internal/hurl`)

Keep the parser we have, written in Go, for display only. Hurl stays the source of truth for running.

- Why not `hurlfmt --out json`: it's a second binary that many installs don't include, and its output format isn't versioned for outside use.
- Guard against drift: a conformance test parses every `.hurl` file in Hurl's own test suite (vendored as test data) and fails on anything it can't place. Files that use syntax we don't render yet still show, as raw Hurl.

### 4. Pages (`internal/render`, `web/`)

- One embedded HTML template per page type (plan, evidence, ticket index), vanilla JS, no build step, no CDN needed (fonts are optional and fall back to system fonts).
- Data is embedded as JSON in the page. The same page runs read-only (static) or with Run buttons (served).
- Look and behavior follow the approved mockups: grouped by scenario, plain-words checks, expected vs got, failing scenarios first and open.
- Secrets: values from vars marked secret (`api_token`, anything matching `*token*`, `*secret*`, `*password*`, or listed in `showwork.toml`) are masked in every page and in run JSON.

### 5. Agent skills (`skills/`)

Shipped as a Claude Code plugin in the same repo, so one install gets the CLI instructions and the skills together.

- **scope:** turns a conversation or scope doc into a ticket with EARS requirements (`When <trigger>, the <system> shall <response>`), numbered, with open questions listed separately. Writes to Linear or GitHub Issues if connected, else a markdown file.
- **plan:** turns requirements into `.hurl` files following the conventions, runs `showwork lint` and `showwork plan`, and posts the plan link for approval. Approval is a label on the ticket (`plan-approved` by default).
- **verify:** after implementation, runs `showwork run`, fixes and reruns until green (with a cap), publishes, and posts the evidence link on the ticket and PR.

### 6. Publishing

- `showwork publish` only writes files. A GitHub Action (shipped as a reusable workflow) commits them to a Pages branch.
- Paths never change: `/<ticket>/plan-v<N>.html`, `/<ticket>/run-<N>.html`, `/<ticket>/` lists both. Old versions stay, so links in old comments keep working.
- Private by default where the host allows it (GitHub Pages private visibility needs Enterprise Cloud). The docs say this plainly.

## Conventions for .hurl files

- One file per scenario, numbered for order: `01-happy-path.hurl`.
- First comment block: scenario title, then an optional summary after a blank `#`.
- Comment directly above each request: the step's name. `# req: REQ-2` lines are allowed anywhere in that block.
- `vars.env` holds non-secret variables; secrets come from the environment (`HURL_api_token`), never from files in the repo.
- `plan.json` (to become `showwork.toml`) sets the title, ticket and status.

## Repo layout (after the restructure)

```
cmd/showwork/           CLI entry point
internal/hurl/          parser + conformance tests
internal/plan/          plan model, loading, lint
internal/run/           hurl runner, report → run JSON
internal/render/        templates + golden tests
internal/publish/       site layout, index pages
web/                    page templates (embedded)
schema/                 plan.v1.json, run.v1.json
skills/                 scope, plan, verify (Claude Code plugin)
examples/campaign-sync/ sample plan
examples/mockapi/       sample API
docs/                   design, conventions, publishing guide
.github/workflows/      ci.yml, release.yml, pages.yml (reusable)
```

## Quality bar for a release

- CI on every push: `go vet`, `staticcheck`, tests with race detector, golden tests for every page type, conformance test, an end-to-end job that runs the examples against the mock API with a pinned Hurl version.
- Releases with GoReleaser: binaries for macOS, Linux and Windows, a Homebrew tap, `go install` support, checksums, a changelog from commits.
- Semantic versioning; the schemas version separately and only change in a major version.
- MIT license (decision below), a README with a 30-second GIF, a docs page built from `docs/` and hosting the example plan and evidence.

## Milestones

| | Milestone | Done when |
|---|---|---|
| M0 | Prototype | Plan page renders from real `.hurl` files. **Done.** |
| M1 | Core | Restructure, `plan` + `run` + `evidence` commands, both schemas, golden tests, CI. |
| M2 | Evidence | Evidence page matching the mockups, failing runs, skipped steps, masking. |
| M3 | Publish | `publish`, ticket index page, reusable Pages workflow, docs site with live examples. |
| M4 | Skills | scope, plan and verify skills as a Claude Code plugin, tried end to end on the example. |
| M5 | v0.1.0 | Release pipeline, Homebrew, README GIF, release video, repo made public. |

The recorded walkthrough for PRs (Playwright drives the evidence page, critical steps first) fits after M5.

## Name

Checked against GitHub repo names on Dec 13. Not checked: trademarks, domains, Homebrew formula names.

| Name | CLI | Why it fits | Taken? |
|---|---|---|---|
| **Showwork** | `showwork` | "Show your work": the agent proves its answer the way a student must. Easy to say in a video. | Open (one 1-star repo). **Recommended.** |
| **Proofsheet** | `proofsheet` | A photographer's proof sheet: every frame on one page. Matches the evidence page. | Open (one 1-star repo). |
| **Greenlit** | `greenlit` | Plan gets the green light, then tests go green. | Small (16-star repo). |
| **Receipts** | `receipts` | "Agents bring receipts." Fun for a launch. | Crowded (5,000+ repos, a 700-star gem). |
| **Earmark** | `earmark` | EARS pun; marks requirements. | Taken by a well-known Elixir library. |
| ~~Vouch~~, ~~Earshot~~, ~~Signoff~~, ~~Proofloop~~ | | | Taken by large projects, or (Proofloop) by an AI tool in the same space. |

## Decisions for you

1. **Name:** Showwork, or another from the list.
2. **License:** MIT (simplest for a tool people adopt at work) or Apache-2.0 (adds a patent grant, some companies prefer it).
3. **Ticket systems in v0.1:** Linear and GitHub Issues, or Linear only.
4. **Hurl versions:** support 5.0 and newer (needs `--report-json`), test against the latest.
5. **When to go public:** at M5, or earlier at M3 so people can follow along.

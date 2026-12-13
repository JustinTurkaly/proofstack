# Proofstack

Proofstack lets an agent prove its own work, in four layers:

1. **Scope to requirements:** turn a conversation, scope and context into a ticket with requirements (EARS first).
2. **Requirements to a plan:** the agent writes a test plan in one shared model (Plan IR).
3. **Plan to tests:** a back end writes native tests from the plan and runs them (Hurl first).
4. **Runs to evidence:** plan and evidence pages a reviewer can read at a glance, posted to tickets and PRs.

The design is in [docs/design.md](docs/design.md). v0.1 ships EARS to Hurl. Today the CLI renders a folder of plain `.hurl` files as a readable plan page; the rest lands ticket by ticket.

## Try it

```sh
# a fake API so the example tests have something to hit (port 8099)
go run ./examples/mockapi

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
go run ./cmd/proofstack spec read --json examples/campaign-sync/spec.md
# and write Spec IR back out as EARS Markdown
go run ./cmd/proofstack spec write examples/campaign-sync/ir/spec.json
```

Run needs [Hurl](https://hurl.dev) on your `PATH`. Rendering and browsing don't.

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
- `plan.json` next to the files sets the page title, ticket, status and a note.
- `vars.env` (or `.env.test`) holds `name=value` lines passed to Hurl. `base_url` is shown in the header.

## Layout

```
cmd/proofstack/          the CLI
core/spec/ core/plan/ core/run/   the three models and their checks
core/render/             plan pages (embedded templates)
schema/                  JSON Schemas for the models, and the validator
formats/spec/ears/       EARS front end: Markdown to Spec IR and back
formats/test/hurl/       Hurl back end: parse and run single steps
examples/campaign-sync/  sample spec (spec.md) and plan: 3 scenarios, 7 steps
examples/mockapi/        fake API the sample plan runs against
docs/design.md           the design
```

## Development

CI runs gofmt, go vet, staticcheck, race tests, govulncheck, and the example plan against the mock API with Hurl. Every PR links its Linear ticket and attaches its evidence.

# Agent verification loop

A package for letting an agent prove its own work:

1. **Scope to requirements:** turn a conversation, scope and context into a ticket with EARS-format requirements.
2. **Requirements to tests:** turn those requirements into end-to-end tests written as `.hurl` files, one file per scenario.
3. **Tests to evidence:** show the test plan and each run as pages a reviewer can read at a glance.

Only step 3 exists so far, as **hurl-ui**. It proves that a folder of plain `.hurl` files can be rendered as a readable test plan.

## hurl-ui

```sh
# a fake API so the example tests have something to hit (port 8099)
go run ./examples/mockapi

# browse the plan, open any step, press Run
go run ./tools/hurl-ui serve examples/campaign-sync      # http://127.0.0.1:8088

# write the same page as one self-contained, read-only HTML file
go run ./tools/hurl-ui render -o plan.html examples/campaign-sync

# print the parsed plan as JSON
go run ./tools/hurl-ui json examples/campaign-sync
```

Run needs [Hurl](https://hurl.dev) on your `PATH`. Rendering and browsing don't.

### What the page shows

- One section per `.hurl` file (a scenario), one row per entry (a step).
- Each row: what the step does, method and path, what it expects, and what it saves for later steps.
- Open a row for the request in its own window, with JSON highlighting, Copy (the step as Hurl) and Run.
- Checks are written out in plain words: `state equals "QUEUED"`, `Location header is present`.
- After Run, each check gets a ✓ or ✕ with the value hurl actually got, plus the response.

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
- `vars.env` (or `.env.test`) holds `name=value` lines passed to hurl. `base_url` is shown in the header.

## Layout

```
tools/hurl-ui/          Go server, render command and the page (stdlib only)
examples/campaign-sync/ sample plan: 3 scenarios, 7 steps
examples/mockapi/       fake API the sample plan runs against
```

## Next

- Evidence page built from `hurl --test --report-json` output.
- Publish plan and evidence pages to GitHub Pages, one URL per plan version and per run.
- The scope-to-EARS and EARS-to-Hurl steps.

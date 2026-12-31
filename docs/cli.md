# Proofstack CLI reference

Every command, with the example in `examples/campaign-sync`. The [README](../README.md) is the short version.

At a terminal the output is in color, with marks for passed and failed and a spinner while a run waits. Piped output, files, CI logs and `--json` stay plain and unchanged. `NO_COLOR` turns color off, and wins. `FORCE_COLOR` (or `CLICOLOR_FORCE`) turns color on where there is no terminal, but the lines still don't move: only a terminal, or `PROOFSTACK_SPINNER=1` as the recordings in `tools/gif` use, gets the spinner.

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

# --record also films the run. For API tests (Hurl, curl), it films a
# walkthrough of the evidence page: it scrolls through every scenario and
# opens the key steps (failed ones, steps marked critical, or else each
# scenario's first step), and saves .proofstack/recordings/walkthrough.gif.
# For browser tests (Playwright), it films the product itself: a screenshot
# after each step, with a caption, makes one clip per scenario
# (.proofstack/recordings/01-sc-1.gif, ...). Key steps stay on screen longer,
# a failed step longest, with what was expected and what came back, and the
# clip ends there. Fields and texts holding a secret value are covered in
# every frame. A clip of up to 5 MB shows in its scenario on the evidence
# page; a bigger one, an MP4 or screenshots are named there.
# gif, mp4 or png (a folder of screenshots); needs the Playwright adapter on
# PATH, and ffmpeg for gif and mp4. --record-max-mb (default 5) caps the size.
go run ./cmd/proofstack run --record gif examples/campaign-sync
go run ./cmd/proofstack run --record gif examples/order-form/playwright

# --replay also records the Go code each request ran in a service you run
# under Delve (dlv exec --headless --listen=127.0.0.1:2345 --api-version=2
# --accept-multiclient --continue ./svc, built with -gcflags=all="-N -l").
# Each plan step gets the function, file, line and values at every line its
# request ran, saved to .proofstack/replay/SERVICE.json; the evidence page gets
# a Replay button on each of those steps. Off unless asked; the address must be
# on this machine; secrets are masked as in the rest of the run.
# --replay-module names the Go module when the service's main package doesn't.
# Limits: --replay-max-steps (2000 a request), --replay-max-time (20s a
# request), --replay-max-requests (200). See docs/replay/design.md.
go run ./cmd/proofstack run --replay demo=127.0.0.1:2345 --replay-module github.com/JustinTurkaly/proofstack --html out/evidence.html examples/replay/demo/curl

# read one step's recording: text, or JSON for an agent
go run ./cmd/proofstack replay show --limit 40 examples/replay/demo/curl SC-1.1
go run ./cmd/proofstack --json replay show examples/replay/demo/curl SC-1.1

# replay phase 2: follow a request through several services. --replay-entry
# SERVICE=REGEX also records each call of the matching functions, such as a
# message handler; requests that share a W3C trace ID become one chain of hops
# on the step. replay show lists the hops, and --hop N shows one of them.
go run ./cmd/proofstack run --replay orders=127.0.0.1:2346 --replay kitchen=127.0.0.1:2347 --replay-module github.com/JustinTurkaly/proofstack/examples/chaindemo --replay-entry 'kitchen=\.handle$' --html out/evidence.html examples/replay/chain/demo/curl
go run ./cmd/proofstack replay show --hop 2 examples/replay/chain/demo/curl SC-1.1

# or write the evidence page later from a saved run
# (--plan adds the request each step sent)
go run ./cmd/proofstack evidence --plan examples/campaign-sync examples/campaign-sync/.proofstack/run.json

# the same plan as bash + curl + jq scripts, for a machine without Hurl
# (read refuses a script edited by hand: change the plan and emit again)
go run ./cmd/proofstack emit --to curl -o out/curl examples/campaign-sync/ir/plan.json
go run ./cmd/proofstack run --vars examples/campaign-sync/vars.env --html evidence-curl.html out/curl

# the same without saved scripts: the folder keeps the plan, and each run
# makes the scripts in a temporary folder
go run ./cmd/proofstack emit --to curl --source-only -o out/curl-source examples/campaign-sync/ir/plan.json
go run ./cmd/proofstack run --vars examples/campaign-sync/vars.env --html evidence-source.html out/curl-source

# a JUnit XML report from any other tool becomes Run IR and an evidence page
go run ./cmd/proofstack run --html evidence.html results.xml

# is every requirement tested, and did it pass? exits 1 if anything is uncovered
go run ./cmd/proofstack coverage --run examples/campaign-sync/.proofstack/run.json examples/campaign-sync

# hold a back end to the conformance suite; exits 1 on any problem
go run ./cmd/proofstack conformance --format curl

# copy the pages into a static site folder, with a stable link for each and an index per ticket
# (a recording from run --record publishes beside them, at walkthrough.gif)
go run ./cmd/proofstack publish --site site plan.html evidence.html examples/campaign-sync/.proofstack/recordings/walkthrough.gif
```

The evidence page is one HTML file with no scripts and nothing loaded from elsewhere, so it can be attached anywhere. It opens with every failing step, each linked, then shows each scenario with a mark on every step. A failed check reads "expected … Got …" beside the response that came back, a skipped step names the step that stopped it, and secret values show as `••••`.

In a `.feature` file each Rule is one requirement, and so is a Feature that has an id tag or no Rules. Tags give the ids: `@REQ-1` on a Rule, `@SC-1` on a Scenario (an id tag is a letter, a dash and a number). A scenario covers the Rule it sits in and a Feature that is a requirement, plus any requirement it names in a tag. A Scenario Outline becomes one scenario per example row (`SC-4.1`, `SC-4.2`, ...). A Rule written as an EARS sentence is read as EARS too, which is how `spec.feature` and `spec.md` give the same Spec IR.

Coverage joins the spec, the tests and the run by requirement id. It lists requirements that no scenario covers first, along with scenarios that have no steps and covered ids the spec doesn't have. The plan and evidence pages show the same gaps at the top whenever the folder has a spec.

Running a Hurl folder needs [Hurl](https://hurl.dev), and Proofstack finds one itself: the `hurl` on your `PATH` (with a warning when it isn't 8.0.1, the version CI uses), else Hurl 8.0.1 fetched into Proofstack's cache and checked against a SHA-256 pinned in Proofstack, else the pinned Hurl image under Docker. `PROOFSTACK_HURL_SKIP=path,fetch,container` leaves ways out (`fetch` on a machine that mustn't download), and `PROOFSTACK_CACHE_DIR` moves the cache. The fetched Linux build needs libcurl and libxml2. The container uses host networking, which Docker Desktop on macOS has only when host networking is turned on in its settings. `examples/hurl-anywhere` tests each way. A curl folder needs bash, curl and jq. Rendering and browsing need neither. Commands find a folder's format from its files (`.hurl` files, `.sh` scripts beside `proofstack.sh`, or `proofstack.plan.json`), so `read`, `run`, `status`, `coverage` and `plan` work on both. `serve` runs steps with Hurl, so it takes Hurl folders only.

A curl folder holds one script per scenario and a shared `proofstack.sh` runtime. Each step carries its Plan IR in a `# plan:` comment, which is how `read` gets the plan back exactly and how it spots a script someone edited.

Generated scripts can be a lot of lines to keep in a repo. `emit --to curl --source-only` writes `proofstack.plan.json` (the scenarios, as Plan IR) in place of the scripts and their runtime, beside the usual `proofstack.json`. `run` makes the scripts in a temporary folder and removes them after, and `read`, `lint`, `plan`, `status`, `coverage` and the rest work as they do on saved scripts. The plan, its fingerprint and the evidence are the same either way.

- **Changing the tests.** Emit again with the same flags, or edit `proofstack.plan.json`: every command checks it as it reads it. It holds scenarios only: the title, variables, environment and review status stay in `proofstack.json`, and setup blocks are written out by `emit`. As with `.hurl` files, an edit by hand leaves the status as it was, so set it back for a new review; emitting a changed plan does that itself.
- **Switching a folder over.** `proofstack emit --to curl --source-only DIR` swaps the scripts saved in DIR for their source. `proofstack.json`, with its approval, and every other file stay as they are. If a script or the runtime was edited, it refuses and changes nothing.
- **Seeing a script.** A page or an error may name a script and a line, such as `01-happy-path.sh:12`. `proofstack read DIR > plan.json` and `proofstack emit --to curl -o /tmp/scripts plan.json` write that very script.
- **Going back.** `emit` without the flag refuses such a folder, so scripts don't come back by accident. Delete `proofstack.plan.json` first.
- **Native steps.** Code written for curl that opens a file next to its script won't find it, since the script runs somewhere else. Name the file from the folder `run` starts in.

The curl back end also runs `cli` steps: a command with its args, env and working folder (`dir`, relative to where `run` starts). It checks the `exit_code`, `stdout` and `stderr`, can read `stdout` as JSON with `json` checks, and can capture any of them for later steps. `{{name}}` fills in the command, args, env and dir, and secret values are masked in the recorded output. A command that runs longer than `PROOFSTACK_TIMEOUT` seconds (30 by default) is stopped and the step errors; that needs `timeout` (or `gtimeout` from coreutils on macOS) on the `PATH`, and without it a command runs as long as it takes. A bare command name is looked up with the step's own env, so a step can set `PATH` to reach its tool. The evidence page shows the command and its output beside each check. Hurl runs HTTP only, so a plan with `cli` steps needs `--to curl`.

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

Four commands exist for agents in particular:

- `proofstack explain [TOPIC]` lists everything Proofstack can do, grouped by area (where things stand, specs, plans and tests, running and evidence, proof the tests are good, approvals, cost, sharing, formats, agents), each with a usage line and what it does. With `--json` each capability also names its MCP tool. A topic keeps only what matches the start of a word, such as `proofstack explain replay`, and exits 2 when nothing does. The list lives beside the commands in `cmd/proofstack/explain.go`, and a test fails when a command or MCP tool is missing from it. `envstack explain` does the same for Envstack.
- `proofstack guide` prints the loop (scope, plan, verify, share) and its rules in under 30 lines. An agent reads it once per session.
- `proofstack lint DIR` checks a test folder before review: ids that are missing or repeated, scenarios that cover no requirement or one the spec lacks, secret values in `proofstack.json` or `vars.env` and credential headers written into a test, and steps the chosen format can't run (`--to curl` checks another format too). Every finding comes with a fix, and errors exit 1.
- `proofstack mcp` serves the CLI as MCP tools over stdio. Each tool takes the command's flags as arguments and answers with the same JSON as `--json`.

The repo is also a Claude Code plugin marketplace. The plugin adds five skills, scope, plan, verify, features and review, which call only proofstack commands, an explain skill that runs `proofstack explain` and `envstack explain` and explains what both tools can do, and wires up `proofstack mcp`. It needs the `proofstack` binary on PATH:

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
- `# @scenario SC-1 covers=REQ-1` and `# @step SC-1.1 covers=REQ-1` lines set ids and the requirements a scenario or step covers. `proofstack emit` writes them; without them, ids are numbered. Ending the line with `critical` marks a scenario or step that a recorded walkthrough (`run --record`) stops on and opens. In a Playwright spec, a `// critical` line at the top of a step, or `tag: "@critical"` on the test, does the same.
- `vars.env` (or `.env.test`) holds `name=value` lines passed to Hurl. `base_url` is shown in the header.

### Database checks

A `sql` step checks what an API call wrote. In Plan IR:

```json
{
  "id": "SC-1.2", "kind": "sql", "name": "The campaign row was saved",
  "sql": {
    "connection": "db",
    "query": "select name, status from campaigns where id = $1",
    "params": ["{{campaign_id}}"]
  },
  "expect": [
    {"subject": "row_count", "op": "equals", "value": 1},
    {"subject": "row", "row": 0, "column": "status", "op": "equals", "value": "DRAFT"}
  ]
}
```

- `connection` names a var (letters, digits and `_`); a connection string written there is refused. Set it outside the test files: `PROOFSTACK_VAR_db=postgres://...`, an environment variable named `db` or `DB`, or `--vars`. Mark it `"secret": true` in the plan's vars. It never shows up in Run IR or on the pages.
- A query is one SQL statement. Queries run read-only, in a read-only transaction. That stops ordinary writes, but a superuser can still reach outside the database (for example `COPY ... TO PROGRAM`), so connect as a role that has only the rights the checks need. Add `"write": true` to a step that has to change data. A write step can't retry, because each try would write again.
- Checks see the values as JSON: numbers stay exact, even a bigint or a `numeric`. A column whose name looks secret (`password`, `token` and the like) is masked in the rows, checks and captures.
- A `wait` can't target a sql step or wait across one.
- `row_count`, `row` (the row that `"row"` numbers from 0, as an object, or one cell of it with `"column"`) and `column` (every value in that column, as a list) can be checked and captured.
- Works with Hurl and curl folders today; `proofstack run` runs the queries between their steps. Postgres only for now.

### Live steps

A `live` step checks what connected clients were told. It drives one or more named WebSocket clients, which stay connected until the scenario ends, so an HTTP step can post a message and the next live step can check who heard it. In Plan IR:

```json
{
  "id": "SC-1.1", "kind": "live", "name": "Ana's message reaches Ben",
  "live": {
    "actions": [
      {"do": "open", "client": "ana", "url": "{{base_url}}/socket/websocket", "protocol": "phoenix",
       "query": [{"name": "token", "value": "{{ana_token}}"}]},
      {"do": "join", "client": "ana", "topic": "room:tea"},
      {"do": "open", "client": "ben", "url": "{{base_url}}/socket/websocket", "protocol": "phoenix",
       "query": [{"name": "token", "value": "{{ben_token}}"}]},
      {"do": "join", "client": "ben", "topic": "room:tea"},
      {"do": "send", "client": "ana", "topic": "room:tea", "event": "say", "payload": {"text": "The kettle is on"}}
    ]
  },
  "expect": [
    {"subject": "rows", "where": {"client": "ana", "reply_to": "say"}, "op": "match", "value": {"payload.status": "ok"}},
    {"subject": "rows", "where": {"client": "ben"}, "op": "in_order",
     "value": [{"event": "joined"}, {"event": "message", "payload.text": "The kettle is on"}]}
  ]
}
```

- **Actions** run in order: `open`, `join`, `leave`, `send`, `close` (a polite goodbye) and `drop` (cut with none, as a lost network does). Opening a client again after a `close` or `drop` reconnects it. `http` and `https` addresses work as `ws` and `wss`, and `open` takes `headers` and `query`.
- **`"protocol": "phoenix"`** speaks Phoenix channels, version 2: `join` and `leave` wait for the server's answer, a `send` names its `topic` and `event`, and heartbeats go out on their own. Without it, a message is a JSON `payload` or plain `text`, and only `open`, `send`, `close` and `drop` apply. Binary messages are recorded by size only.
- **Rows.** Every message since the scenario began is a row for `rows`, `row_count`, `row` and `column`, with the fields `client`, `conn` (1 for a client's first connection, 2 after it reconnects), `dir` (`in`, `out` or `state`), `topic`, `event`, `reply_to` (what a Phoenix answer answers) and `payload`. A dotted name reaches inside, and a number picks from a list: `payload.history.0.text`. `state` rows say what happened to a connection: `opened`, `refused`, `joined`, `join_refused`, `left`, `closed`, `dropped`.
- **Order.** `in_order` takes a list of objects and passes when rows matching each come one after another; other rows may stand between. Each client's own messages are in the order it got them. Between two clients the order is when each message reached Proofstack, so narrow with `"client"`.
- **Waiting.** The checks wait up to `timeout_ms` (5000 when it isn't set) for messages to arrive, so a live step needs no `eventually`. To prove that something did *not* arrive, or arrived only once, set `listen_ms`: the step listens that long before it checks. A step that checks for nothing without listening is refused.
- **Two clients race.** Over plain WebSockets, a server may read Ana's message before Ben's join. Check that both are in before the next step sends, as `examples/live-steps` does. A Phoenix `join` already waits.
- **When something breaks.** A client the server refuses, closes or loses fails the step with the server's own words, and so does a crashed channel (`phx_error`), unless one of the step's checks looks for that very event: it names the `event`, and the client, topic and reason it gives are the ones that happened. When it happens after the scenario's last live step, that step fails.
- Vars and captures fill `{{name}}` in actions and in the step's own checks. A capture takes `where`, as in `{"name": "id", "subject": "row", "row": 0, "column": "payload.response.id", "where": {"reply_to": "say"}}`. Secret vars, and message fields and query values with secret-looking names, are masked. `lint` warns when a plan writes one out.
- Works with Hurl and curl folders, like sql steps. A `wait` can't target a live step.

### Calls

A live client with `"protocol": "livekit"` is a participant in a call on a [LiveKit](https://livekit.io) server, so a plan can prove who joined, who heard whom and which captions arrived:

```json
{
  "id": "SC-1.2", "kind": "live", "name": "Ben hears Ana",
  "live": {
    "actions": [
      {"do": "open", "client": "ana", "url": "{{call_url}}", "protocol": "livekit",
       "query": [{"name": "token", "value": "{{ana_token}}"}]},
      {"do": "open", "client": "ben", "url": "{{call_url}}", "protocol": "livekit",
       "query": [{"name": "token", "value": "{{ben_token}}"}]},
      {"do": "play", "client": "ana", "tone": 440}
    ]
  },
  "expect": [
    {"subject": "rows", "where": {"client": "ben"}, "op": "in_order",
     "value": [{"event": "heard", "payload.who": "ana", "payload.tone": 440}, {"event": "quiet", "payload.who": "ana"}]}
  ]
}
```

- **What it needs:** the program `prooflive-livekit` on PATH, `go install github.com/JustinTurkaly/proofstack/adapters/livekit/prooflive-livekit@main`, and a server to call. LiveKit's own `livekit-server` runs on the same machine, with no account. [live-drivers.md](live-drivers.md) has more.
- **Joining.** `open` takes in its `query` a `token` your app's server made, which proves that part too, or `room`, `api_key` and `api_secret`, and it makes one. With those, the participant's name is the client's unless `identity` says another, and `"kind": "agent"` joins as an agent.
- **Speaking.** `play` plays a steady tone as the participant's microphone: `tone` from 200 to 4000 Hz in tens, for `ms` milliseconds (1000 when it isn't set). Give each participant a tone of its own, and a check can tell who was heard.
- **Sending.** `send` with the topic `lk.transcription` is a caption, with `who` spoke, `text` and `final` in its payload. With `lk.chat` it is a chat message, and with any other topic, or none, a data message.
- **Rows.** What a participant noticed has `dir` `in` and `payload.who`: `joined` and `left` (with `payload.kind` `agent` for one), `heard` (`payload.tone`, left out when the sound isn't one steady tone, and `payload.level_db`), `quiet` (after `payload.ms`), `caption` (`payload.text`, `payload.final`), `text` and `data`.
- **What still needs a person.** These checks show that sound arrived, from whom and when. They can't say how it sounds: echo, noise, clipping or a voice that breaks up. The evidence page says so. Nor do they use a real microphone, speaker or the app's own call screen.
- **Slow news.** A LiveKit server can take a second or three to tell those already there that someone joined, so leave `timeout_ms` at its default for that check.
- **When a call breaks.** A participant that loses the call, or can't decode what someone sends, fails the step with the reason. It doesn't join again on its own, so a lost network never reads as everyone else leaving.
- `drop` isn't there for a call; `close` leaves it. `examples/call-steps` is a whole plan against a local server.

### Speed steps

A `speed` step measures one thing many times and fails when a limit is broken. In Plan IR:

```json
{
  "id": "SC-2.1", "kind": "speed", "name": "The list opens fast",
  "speed": {
    "request": {"method": "GET", "url": "{{base_url}}/rooms"},
    "samples": 50, "rounds": 3, "warmup": 5, "concurrency": 2
  },
  "expect": [
    {"subject": "p95", "op": "at_most", "value": 200},
    {"subject": "error_rate", "op": "at_most", "value": 0}
  ]
}
```

- **What it measures** is one of:
  - `request`: an HTTP request, until its whole answer is read. A status of 400 or more is a failed sample.
  - `command`: a command, until it exits. Any exit but 0 is a failed sample.
  - `start`: a program's start-up, from launch until `ready_url` answers or its output holds `ready_output`. The program, and what it started, is stopped after each sample.
  - `message`: a live message, from the send until every client in `to` has it. `match` gives the fields of the row that shows it arrived. The clients are opened by a `live` step above.
- **Checks** look at `p50`, `p95`, `p99`, `mean` and `max` (milliseconds), `error_rate` (0 to 1) and `per_second`, with `at_most`, `less_than`, `at_least` or `greater_than`. Any failed sample fails the step, unless a check looks at `error_rate`. A percentile is of every sample taken, with a failed one ranked slowest, so it has no number when it falls on a failure. `mean` and `max` are of the samples that worked.
- **Samples.** `samples` is per round: 20 when it isn't set, over 3 `rounds`. `p95` needs at least 20 and `p99` at least 100, and a plan that asks with fewer is refused. `warmup` samples run first and don't count.
- **Busy machines.** Each limit is judged on the middle round's number, so one bad round can't fail the step and one lucky round can't pass it. The evidence page shows every round, and says when they disagree. `error_rate` is the exception: it counts the failed samples of every round, because a failure isn't noise. If a limit still fails now and then on a shared CI runner, use 5 rounds or a limit with more room, rather than a retry: a speed step can't have one. Limits in CI catch something getting much slower. To hold an app to a number on a user's machine, measure it on a machine like theirs.
- `{{sample}}` is the sample's own number, for a request or message that must differ each time. A `message` needs it, so a late message can't pass for the next one.
- Limits on the step itself: 1000 samples a round, 50 at once, 1000 messages. For heavy load, use a load testing tool.
- Works with Hurl and curl folders, like sql steps. `examples/speed-steps` shows all four.

### App steps

An `app` step proves a native app's screens. It is one step of the app's own UI test, on a Mac, an iPhone or anything else Xcode tests. In Plan IR:

```json
{
  "id": "T-1.2", "kind": "app", "name": "Three presses count to 3",
  "app": {"test": "TallyTests/testCounting"},
  "expect": [{"subject": "shown", "name": "Count", "op": "equals", "value": "3"}]
}
```

`proofstack emit --to xcuitest -o TallyUITests plan.json` writes the plan, a Swift helper and an export script. Add `ProofstackSteps.swift` to the UI test target, and say in the test which step it is on and what it sees:

```swift
step("T-1.2", "Three presses count to 3") {
    for _ in 1...3 { app.buttons["Add one"].click() }
    see("Count", app.staticTexts["count"], becomes: "3")
}
```

On the Mac, run the tests and save what they found. Then anything can read it:

```sh
xcodebuild test -scheme Tally -destination 'platform=macOS' -resultBundlePath Tally.xcresult
TallyUITests/export-results.sh Tally.xcresult     # needs Xcode 16 or later
proofstack run --html evidence.html TallyUITests  # on any machine
```

- **The plan judges.** `see` records what the app showed. The plan holds it to the expected value with the ordinary operators, so a step can fail that Xcode was happy with. `see` with an element waits for it to appear, 5 seconds unless `within` says otherwise, and `becomes` waits for its text.
- **Failures.** A broken `XCTAssertEqual` shows its two values as expected and got: give what the app showed first, then what was wanted.
- **Pictures.** Each step ends with a picture of the app's window. When the test plan asks Xcode for screen recordings, the recording shows on the scenario if it is under 5 MB, and is named otherwise. A secret on the screen is in the picture: proofstack can't mask it.
- **Not run is not passed.** A step with no result is an error, and says so. One scenario is one test. A test that skips itself part-way isn't a pass either.
- **From another commit.** The results are saved as proof of the commit that is checked out when the script runs, so run it right after the tests. `run --commit` refuses results from a different commit, or saved with files changed.
- **One device at a time.** Results from two devices or configurations are refused, so save each on its own. When the test plan tries a failed test again, only the last try counts, and the page shows how many there were.
- `results/` is output. Keep it out of git.

**A cloud Mac.** With no Mac of your own, GitHub Actions can run the tests and hand the results to a Linux job:

```yaml
jobs:
  ui-tests:
    runs-on: macos-15
    timeout-minutes: 20
    steps:
      - uses: actions/checkout@v7
      - run: xcodebuild test -scheme Tally -destination 'platform=macOS' -resultBundlePath Tally.xcresult
        continue-on-error: true # the plan decides
      - run: TallyUITests/export-results.sh Tally.xcresult
      - uses: actions/upload-artifact@v7
        with: {name: ui-results, path: TallyUITests/results}
  evidence:
    needs: ui-tests
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v7
      - uses: actions/download-artifact@v8
        with: {name: ui-results, path: TallyUITests/results}
      - run: proofstack run --html evidence.html TallyUITests # with proofstack installed
```

[GitHub's prices](https://docs.github.com/en/billing/reference/actions-runner-pricing) in December 2026 were $0.062 a minute for a standard Mac and $0.006 for Linux, and free on a public repo. In a private repo, run the Mac job when the app changes rather than on every push.

`examples/app-steps` has a tiny Mac app, its tests and two saved results.

### Seed steps

A `seed` step makes the data a scenario needs through Envstack, before the requests that use it. In Plan IR:

```json
{"id": "SC-1.1", "kind": "seed", "name": "Make an active draft",
 "seed": {"factory": "db.app.drafts:active", "set": [{"name": "name", "value": "Spring sale"}], "as": "draft"}}
```

- Give `factory` (with `:trait` names after it, `count` for more than one record, `set` for field values, which can use `{{vars}}`, and `as` for the var names) or `dataset`, never both. It runs `envstack data make` or `envstack data load`.
- Each field of the made record becomes a var for later steps: `{{draft_id}}`, `{{draft_name}}`. With `count` above 1, `{{draft_1_id}}`, `{{draft_2_id}}` and so on, the first record also without a number, and `{{draft_count}}`. Without `as`, the factory name is the start of the var names (`db_app_drafts_id`). Fields with secret names are masked.
- A seed step has no `expect`, `capture` or `retry`: it passes when Envstack makes the data. When it fails, the evidence page shows the command, what was asked for and Envstack's own error and fix.
- `envstack` has to be on PATH; a plan with seed steps stops before its first step without it. `run --stack` and `--instance` reach the seed steps too, and so does the instance a `requires` block started. Envstack itself reads `ENVSTACK_FILE` and `ENVSTACK_INSTANCE` when `--file` and `--instance` aren't given.
- Works with Hurl and curl folders, like sql steps. A `wait` can't target a seed step or wait across one.

### Shared setup steps

When scenarios start the same way, write the setup once as a block and list it under each scenario's `setup`. In Plan IR:

```json
"blocks": [
  {"id": "advertiser", "title": "An advertiser", "params": [{"name": "name"}],
   "steps": [{"id": "make", "kind": "http", "name": "Make {{param.name}}",
     "request": {"method": "POST", "url": "/advertisers", "body": {"json": {"name": "{{param.name}}"}}},
     "capture": [{"name": "advertiser_id", "subject": "json", "path": "$.id"}]}]},
  {"id": "campaign", "title": "A live campaign", "params": [{"name": "owner"}, {"name": "budget", "default": "100"}],
   "setup": [{"block": "advertiser", "args": [{"name": "name", "value": "{{param.owner}}"}]}],
   "steps": [{"id": "draft", "kind": "http", "name": "Draft a campaign", "request": {"method": "POST", "url": "/campaigns?budget={{param.budget}}"}}]}
],
"scenarios": [
  {"id": "SC-1", "title": "Pause a live campaign", "setup": [{"block": "campaign", "args": [{"name": "owner", "value": "Acme"}]}],
   "steps": [{"id": "SC-1.1", "kind": "http", "name": "Pause it", "request": {"method": "POST", "url": "/campaigns/{{advertiser_id}}/pause"}}]}
]
```

- A block's steps are ordinary steps. `{{param.NAME}}` is filled in wherever it appears; a param with no `default` must be given in `args`. A block can run other blocks first with its own `setup`, and pass its params on.
- `proofstack emit` writes a block's steps into every scenario that uses it, before the scenario's own steps, so the files run with the back end alone. Each step gets the id `SCENARIO.BLOCK.STEP` (`SC-1.campaign.advertiser.make` above), and a second use of a block in the same place is `BLOCK-2`. Captures keep their names, so the scenario's steps can read them.
- The evidence page shows each block's steps under its title, closed, and open when one of them failed.
- `proofstack lint PLAN.json` checks a Plan IR file before its tests are written: a block that isn't there, one that runs itself, and params that are missing or unknown, each with its line. `emit` refuses such a plan too.
- A scenario's own `wait` can't point at a block's step; put the wait in the block.

### Pictures

`proofstack gallery DIR` puts every PNG picture in a folder on one page: `gallery/index.html`, with the pictures beside it, or another folder with `-o`. It takes pictures from anywhere: a browser script, a phone simulator, a designer. A picture's group is its folder and its name is its file's, or a `pictures.json` in the folder names, groups and orders them. Each label becomes a filter on the page:

```json
{
  "title": "Tea shop screens",
  "pictures": [
    { "file": "cart/empty.png", "group": "Cart", "name": "Empty", "labels": { "Size": "Phone", "Look": "Night" }, "note": "first visit" }
  ]
}
```

`--before OLD` holds each picture against the one with the same file name in an older folder. The page then marks what changed, what is new and what is gone, shows a changed picture before, after and with what differs in red (unless that is too little to mark, which it says), and has a button that keeps only those. `--json` lists them under `moved`. The comparison is Playwright's own (`toMatchSnapshot`), through the Playwright adapter, and any change of a pixel's color counts; `--threshold 0.2` lets small ones pass. It is a page to look at, not a test: a change doesn't fail the command. Pictures only compare well when the same browser on the same machine drew both, with clocks and animations held still.

### Feature map

A `features/` folder lists the app's user-facing features: a `README.md` that links one Markdown file per feature. Each file has the sections Sub-features, How to get to it (user point of view), Driving it and Gotchas, and a Covered by section:

```markdown
## Covered by
- Requirements: REQ-3, REQ-4
- Plans: tests/e2e/campaigns
```

Plans are test folders or Plan IR files, relative to the folder that holds `features/`. `proofstack coverage --features features` reports each feature, covered when it names a requirement and a plan and its plans test every requirement it names. It also reports a file the README doesn't list, a link to a missing file and a missing section, and exits 1 on any of these. Given a test folder too, it prints the requirement coverage first and the features after it. The features skill drafts the top features when a repo is onboarded; `examples/feature-map` shows a map with one uncovered feature.

### Proven-only review

The review skill starts two or more reviewers on a PR, each in its own git worktree, and has them try to break it against the PR's intent (its description and linked tickets). A reviewer writes each finding with the command that shows it and the output the intent requires (`want`), into a `proofstack.findings/v1` file. `proofstack findings FINDINGS.json` reruns every command:

- a finding whose rerun still breaks `want` is kept, and findings with the same `root_cause` are merged into one;
- a finding with no command (a style, naming or "could break later" remark) is left out, and so is one that doesn't reproduce; one that doesn't finish in time is kept, since the hang is the failure;
- a `missing-requirement` finding must bring the EARS line and the Plan IR step that would add it, and both are checked.

It exits 1 while any finding is kept, which blocks the merge, 0 when none is, and 2 when the file has problems. `--markdown FILE` writes the PR comment, with each kept finding's repro and the dropped ones folded away. `examples/proven-review` shows a review with two findings kept (one merged from two reviewers) and two left out.

### Mutation testing

A passing test proves a requirement only if it would fail with the requirement's code broken. `proofstack mutate --src FILE DIR` makes one small change at a time to the code (a flipped comparison such as `<` to `<=` or `==` to `!=`, the other arithmetic or logic operator, `true` to `false`, a number one higher), runs the test folder after each change and puts the file back before the next. Comments, text in quotes and docstrings are left alone. The tests must pass on the code as it is first.

Each test is linked to requirements through its scenario's or step's `covers`. `--src REQ-1,REQ-2=FILE` says which requirements a file is the code for; a bare `--src FILE` links it to every requirement the plan covers. A requirement is **strong** when a linked test failed on every change to its code, **partial** when on some, **weak** when on none (the tests pass, and still pass with the code broken), and **untested** when no change could be made. A run that hangs past `--timeout` counts as caught. `--max N` (default 40) caps the changes per file, spread through it.

It writes `DIR/.proofstack/mutation.json` (or `-o FILE`), and exits 1 on a weak requirement only with `--fail-weak`. `--markdown FILE` writes the PR comment. `proofstack run --mutation FILE` and `proofstack evidence --mutation FILE` show the result on the evidence page. Each change is made in place, with a copy kept in `DIR/.proofstack/mutate-backup` until the file is back, so run it on a checkout, not on files open in an editor. Every write gets a newer modification time, so bytecode caches and build tools never reuse a stale result. `examples/mutation-testing` checks it on a made-up library's loan rules: the late fee tests are strong and the loan length test is weak.

### What a PR cost to build

`proofstack usage collect` reads the agent's own session logs for a branch (Claude Code's JSON Lines transcripts under `~/.claude/projects`, or `--logs DIR`) and records each model it ran, the token counts the model API returned (input, output, cache read, cache write) and the session time, totalled over every session and review pass on that branch. A reply counts once, even when it is written over several log lines or copied into a resumed session, and a session's time counts only its stretches on the branch. Lines from other branches are left out, and so are lines from folders outside this repo's checkouts and worktrees; `--cwd` names other folders instead, and `--cwd any` keeps every folder. `--ci FILE` adds the PR's billable minutes from `scripts/actions-cost --pr N --json`. Nothing is estimated: a count the logs don't hold is listed under `unknown`. It writes `usage/BRANCH.json`; commit it with the PR. `--markdown FILE` writes the lines for the PR description's `## Agent usage` section.

`proofstack run --usage FILE` and `proofstack evidence --usage FILE` put that file in the run and show it on the evidence page beside the CI minutes. `proofstack usage report --by pr|ticket|day|project [--tz ZONE] usage/` totals the files, so you can compare cost before and after a change. `examples/token-tracker` checks all of it against made-up logs.

### Approved specs and plans

Once a person approves a spec and its plan, `proofstack lock approve --by NAME PATH...` fingerprints the files in `proofstack.lock.json` at the repo's root, with each requirement's fingerprint, who approved them and when. The lock's `mode` says how far an agent may change them:

- **flexible** (the default, for day-to-day work): an agent may add requirements and change specs and plans. `proofstack lock check` passes and lists each file added, changed or removed, and which requirements moved, for the PR comment.
- **strict** (for production): `proofstack lock check` exits 1 while a PR adds, changes or removes an approved spec or plan and no person has approved the change (`--approved-by NAME`).

`overrides` set another mode for the branch a PR merges into (`--branch`, a glob in the lock) or an environment (`--env`, default `$PROOFSTACK_ENV`), the last match winning, such as `{"branch": "release/*", "mode": "strict"}`. A file under `watch` (default `**/spec.md`, `**/*.feature`, `**/ir/plan.json`, `**/proofstack.plan.json`) that isn't approved counts as added. `--base REF` judges the PR by the lock as it is on the base branch, so a PR that re-approves its own changes still fails, and a change to the lock file itself, or its removal, is a change to approve. When the base branch has a lock file, `.github/workflows/lock.yml` checks each PR with a checker built from the base branch, and the PR's files are only read. It runs on `pull_request`, since `pull_request_target` runs never started in this repo, so a PR that edits the workflow itself can skip the check; that edit shows in its diff, and CODEOWNERS or a ruleset on the file closes the gap. It counts an approving review of the PR's latest commit by someone other than the PR's author, not withdrawn since; a submitted or dismissed review re-runs the check. It posts the result as one PR comment. `examples/lock-modes` shows both modes on a made-up library's loan rules.

### Page styles

Plan and evidence pages come in three built-in looks: `default` (the dark page), `light` (a light page that also prints cleanly) and `compact` (smaller type and spacing, more on a screen). [The same plan and run in each style](https://proofstack-ba2.pages.dev/styles/) is on the docs site.

```sh
proofstack style list                 # the styles this repo can use, and which one it uses
proofstack style use light            # saves it in proofstack.config.json
proofstack style eject light          # copies it to proofstack-styles/light.css to edit
proofstack style add --name night --sha256 HEX --use https://example.com/night.css
```

Setup asks: `envstack init --evidence-style NAME` sets it with the stack file, and the plugin's onboarding skills ask which look the team wants. Change it later with `proofstack style use NAME`.

**Where the choice lives.** `proofstack style use` writes `{"evidence_style": "light"}` to `proofstack.config.json` at the repo's root (found by walking up to that file or `.git`). Commit it: every page rendered under that repo, on a laptop, in CI or by the Pages publisher, takes the same style, so teammates and CI see the same pages. With nothing in the config, `PROOFSTACK_STYLE` sets a default for every repo on a machine or in an organization's CI (set it as an organization variable, the same way as the Pages defaults), and each repo's config overrides it. With neither, the page is the default page, byte for byte as before.

**One page in another style.** `--style NAME` on `plan`, `run`, `evidence`, `serve` and `publish` renders that page, or that publish, in another style without changing the config. The order is `--style`, then the repo's config, then `PROOFSTACK_STYLE`, then the default. A value with a `/` or ending in `.css` is a `.css` file inside the repo, given relative to its root; an absolute path, a path that leaves the repo (symlinks included) or any other kind of file is refused, so a style setting can't pull another file into a page.

**Your own style.** A style is a plain CSS file laid over the page after its own CSS. Every color on the pages is a variable (`--ps-page`, `--ps-text`, `--ps-ok`, `--ps-bad` and so on), so most styles only set variables in a `:root{}` block; any other rule overrides the page's own. `proofstack style eject` copies a built-in into `proofstack-styles/NAME.css`; ejecting `default` gives a file listing every variable with its default value. A file there replaces the built-in of the same name in that repo, and any other name there is a new style. Eject won't overwrite an edited file without `--force`.

**Presets.** `proofstack style add --name NAME --sha256 HEX URL` downloads someone else's style once, over https (or from a local file), checks it against the SHA-256 its author gives, and writes it to `proofstack-styles/NAME.css`, recording the URL and checksum under `presets` in the config. A wrong checksum writes nothing. Commit the file: pages never fetch a style, so CI renders from the pinned copy and works offline.

**What a style can't do.** A style can't load anything from elsewhere or break out of the page: `@import`, `url()` other than a `data:` URI, `image-set()`, `\` escapes outside quoted strings, `</` and HTML comments are refused, and so is a file over 256 KB. A style that doesn't exist, or a URL given as a style, stops the command with exit code 2 and a fix.

### Sharing the pages

`proofstack publish` copies plan and evidence pages into a folder of plain files that any static host can serve. Each ticket gets its own folder. Every page version keeps its own file (`DEMO-142/plan-856b57211481.html`), and the newest plan and evidence are also copied to links that never change (`DEMO-142/plan.html`, `DEMO-142/evidence.html`), which is what goes on the ticket, the PR or the Slack thread. Each ticket folder has an index page listing its plans and runs, newest first, and the site has an index of tickets. Publishing the same page again changes nothing. A recorded walkthrough (a `.gif` or `.mp4` from `run --record`, up to 25 MB) publishes the same way, listed beside the run it shows, with the newest at `DEMO-142/walkthrough.gif`.

The ticket comes from the pages themselves (or `--ticket KEY`). With `--base-url` or `PROOFSTACK_SITE_URL`, the command prints full links. [docs/publishing.md](publishing.md) covers hosting, including the GitHub Pages and Cloudflare Pages workflows in this repo.

### Conformance

Every back end says what it can do in its caps: step kinds, expect subjects, operators, types, captures, and features like `not` and retry. `proofstack conformance --format NAME` holds it to that. It takes a kitchen-sink plan that uses everything a back end might claim and keeps the scenarios the caps cover. It emits them, reads them back and checks the plan comes back the same. Then it runs them against a built-in mock API twice, once where every check should pass and once where every check should fail, and compares each step's status, tries, captures and actual values with the expected results. A claim passes only when a scenario that uses it held up, so a back end that claims more than it does fails and the problem names the claim. Hurl and curl both pass, and CI runs the suite on both.

### Plugins

Any test format can be added as a plugin: an executable on `PATH` named `proofstack-NAME` that answers `caps`, `emit`, `parse` and `run` with JSON. `proofstack formats` lists the formats it can see, built in or plugged in. A built-in wins over a plugin of the same name. [docs/plugins.md](plugins.md) is the protocol, and `examples/plugins/pyhttp` is a small Python plugin that passes the conformance suite.

The Playwright back end is a plugin too, in [adapters/playwright](../adapters/playwright). It writes browser steps as Playwright tests, reads edited tests back and runs them in Chromium. The plan page and the evidence page show each browser step as an action in words, such as "Click the Save button", and the evidence page shows a screenshot of the step that stopped a test. `examples/order-form` is a small plan for a made-up shop page that CI runs in a real browser.

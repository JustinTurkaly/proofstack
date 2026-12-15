# Design: execution replay (HONEY-228)

Status: phase 1 built Dec 14, 2026 (`run --replay`, `replay show`, the Replay button; tested by `examples/replay`). Phase 2 built Dec 15, 2026 (`--replay-entry`, chains of hops, `replay show --hop`, a lane per hop; tested by `examples/replay/chain`).

Pick a step on the evidence page and walk through the Go code that request ran: each line in order, the function and file it was in, and the values it held. An agent reads the same replay as JSON.

1. **Phase 1, one service:** a step-through replay of one Go service for each plan step that called it.
2. **Phase 2, the whole chain:** one request followed through the console, onto Pulsar, into the integration service and out to the mocked ad API, as one timeline.

## The pick: record by stepping Delve, not rr

A spike on Ad Tracer on Dec 14 compared three ways to get a replay.

| | Works in CI | Line by line | Values | What the service needs |
|---|---|---|---|---|
| rr + `dlv replay` | **No** | Yes, forward and back | Yes | A debug build, run under rr |
| Traces (OpenTelemetry spans, Go execution traces) | Yes | No, one span per function at best | Only what code attaches | Code added to every function |
| **Delve, stepped live** | **Yes** | Yes | Yes | A debug build (`-N -l`), run under Delve; it pauses while a request is stepped |

- **rr can't run where the plans run.** It needs the CPU's hardware performance counters. Claude's sandbox (a Firecracker VM) has none, and a probe workflow on GitHub's `ubuntu-latest` runner (AMD EPYC 9V74, run 49205675581) failed the same way: `Unable to open performance counter with 'perf_event_open'`. rr stays useful on a developer's own Linux box, so it is a later, optional mode, not the base.
- **Traces don't give a walkthrough.** Spans show which functions ran and for how long, not the lines between, and each value has to be added in code by hand. Phase 2 still uses trace *context* to link services together; it doesn't use spans as the replay.
- **Stepping Delve gives a real walkthrough everywhere Linux ptrace works.** Proofstack drives a headless Delve, waits for a request at the HTTP server, and steps through the service's own code one line at a time, saving the function, file, line and values at each stop. The saved steps are the replay: you move forward and back through a recording, while the service itself only ever ran forward.

On Ad Tracer, `POST /v1/advertisers` recorded 87 steps in about one second: the handler, the admin check, JSON decoding, validation, the transaction's closure (called back from `pgx.BeginFunc`), the manager lookup, the `INSERT` with the new advertiser's ID filled in, and the JSON response.

## How a recording is made

```
proofstack run --replay console=127.0.0.1:2345 --replay-module github.com/JustinTurkaly/ad-tracer DIR
```

1. **The service runs under Delve.** It is built with `go build -gcflags=all="-N -l"` (no inlining or optimisation, so every line and value is there) and started with `dlv exec --headless --listen=127.0.0.1:2345 --api-version=2 --accept-multiclient --continue ./console`. Envstack will do this for a service marked `replay: true` (follow-up); until then a script or compose override does it. In a container the service needs `cap_add: [SYS_PTRACE]`, Delve listens on `0.0.0.0` inside it, and the port must be published on the host's loopback only (`127.0.0.1:2345:2345`). Don't build with `-trimpath` either way: Proofstack makes file names module-relative itself and expects the full paths Delve reports.
2. **Proofstack connects before the tests start.** It speaks Delve's JSON-RPC API itself (a small client in `core/replay/dlv`), so Proofstack takes no dependency on Delve's Go packages. It puts a breakpoint on `net/http.serverHandler.ServeHTTP`, which every request to a `net/http` server passes through (HTTP/1 and HTTP/2), and a disabled breakpoint on every function in the module. Services that serve HTTP some other way, such as fasthttp, aren't covered in phase 1.
3. **Each request is followed on its own goroutine.** When `ServeHTTP` stops on goroutine G, Proofstack reads the request's method and path, skips health checks (`/health`, `/healthz`, `/ready`, `/readyz`, `/livez`, `/metrics` by default) by continuing at once, and otherwise starts following G. In the module's code it steps into each line; in library code (net/http, pgx, the Pulsar client) it steps out. The module-function breakpoints catch code the library calls back, such as the function passed to `pgx.BeginFunc`. The request ends when `ServeHTTP` returns.
4. **When the tests finish**, Proofstack clears its breakpoints and closes its connection without calling Detach, because Detach would end the headless Delve server and the next run would have nothing to connect to. The service keeps running. Proofstack then matches each recorded request to the plan step that sent it, writes the replay beside the run and links it from the Run IR.

### Other goroutines

Every breakpoint hit stops the whole process, and a step that another goroutine interrupts stays pending until the next continue. So while Proofstack follows G, no other goroutine may stop:

- The `ServeHTTP` breakpoint is disabled, and every module-function breakpoint is enabled with the condition `runtime.curg.goid == G`. Delve checks the condition itself and lets other goroutines run on, so health checks, a Pulsar consumer or a ticker never interrupt the step.
- When the request ends, the module breakpoints are disabled again and `ServeHTTP` is enabled for the next request.
- If a stop still lands on another goroutine (for example a pending step finishing late), Proofstack ends that request's recording there with a note, keeping the steps it has. Waiting on for G risks stepping a goroutine that isn't the request's; the Ad Tracer and demo runs never hit this.

So only one request is followed at a time. Plan steps run one after another, so that is normally the request that matters; a request that arrives meanwhile runs normally and isn't recorded. Goroutines the handler starts itself (an errgroup, a `go func`) aren't followed in phase 1: the replay shows the line that started them.

### Matching a request to its plan step

- If the request carries a `Proofstack-Step` header, that names the step. A test can send it on purpose, and later the runners could add it to every request themselves; path matching stays the fallback.
- Otherwise Proofstack matches in order: the next unmatched `http` step whose method is the same and whose URL path, with each `{{var}}` read as one path segment, matches the request's path.
- A request that matches no step is kept under "Other requests" for the service, so nothing recorded is hidden.

### Limits

Defaults, each with a flag: 2,000 steps per request, 20 seconds of stepping per request (the service is paused while it is stepped, so a test's HTTP timeout must allow for it), 200 requests per run, values cut at 120 characters, at most 12 fields or items shown per value. A request that hits a limit is kept with what was recorded and marked as cut short, with the reason.

On the first line of each call the frame isn't set up yet, so that stop keeps only the arguments: locals and a closure's captured values would read as junk there.

## What is saved

`DIR/.proofstack/replay/SERVICE.json`, schema `proofstack.replay/v1`:

```json
{
  "schema": "proofstack.replay/v1",
  "service": "console",
  "module": "github.com/JustinTurkaly/ad-tracer",
  "root": "/home/justin/ad-tracer",
  "requests": [{
    "seq": 1, "step": "SC-1.2", "matched_by": "path",
    "method": "POST", "path": "/v1/advertisers", "started_at": "2026-12-14T03:37:27Z", "duration_ms": 981,
    "stops": [
      {"n": 0, "func": "internal/console/api.(*API).createAdvertiser", "file": "internal/console/api/advertisers.go", "line": 65, "depth": 0,
       "vars": [{"name": "in", "type": "api.advertiserIn", "value": "{Name: \"Spike Co\", Currency: \"USD\", ...}"}]}
    ],
    "truncated": false
  }],
  "sources": {"internal/console/api/advertisers.go": {"first": 30, "lines": ["..."]}}
}
```

- Function and file names are relative to the module, so a replay reads the same on any machine. `root` is the module's folder on the machine that recorded it, used only to build links that open a file in an editor there. It is saved in the replay and in the evidence page, so a published page shows that folder's path.
- Secret values a test captures during the run (a token from a login step) are masked in the saved replay too, after the run ends.
- `sources` keeps only the lines around the stops (6 each side), read from the service's source files, so the page can show the code without the repo. Lines far from every stop are empty strings, and source lines are masked for secret values and URL passwords.
- A `vars` entry lists the step's arguments and locals that are in scope. Values are rendered by Proofstack from Delve's value tree, so masking applies to every field and map key, not to a finished string.

Each Run IR step that has a replay gets a link, so the run stays small. `schema/run.v1.json` gets this optional property on a step (the step object doesn't allow unknown properties today):

```json
"replay": {"service": "console", "file": ".proofstack/replay/console.json", "seq": 1, "stops": 87}
```

## Secrets

- **Off by default.** Nothing is recorded without `--replay`.
- **Names:** a variable, field or map key whose name passes `run.SecretName` (token, secret, password, api key, auth, credential, session, cookie, private key), or a replay-only extension of it (`dsn`, `hash`, `signature`, `salt`, and `url` or `uri` when the value has a password in it), has its value replaced with `••••`, the same mask the run uses.
- **Values:** every rendered value then goes through the run's own masker: the secret vars the run masks (the vars file's secret-named entries and secret-named `PROOFSTACK_VAR_*`), bearer and basic tokens, and secret-named JSON fields. A value cut for length goes through `Masker.Cut`, so the start of a secret left at the cut is hidden too. Passwords inside URLs (`postgres://user:pass@...`) are masked wherever they appear.
- **Bytes aren't shown.** A `[]byte` value (a raw body, a key), or any named type made of bytes such as `json.RawMessage`, shows only its length.
- **What is read from the request:** only `Method`, `URL.Path` and two headers by name, `Proofstack-Step` and, in phase 2, `traceparent`. Nothing else in the request is loaded.
- **What is loaded of other values:** a pointer to one of the module's own types (an argument or local, not the receiver) is followed one level, so `o *Order` shows its fields; every other pointer isn't, so the receiver (`*API`), a database pool or a client's config show as their type only. Signing and encryption keys (`signingKey`, `hmacKey`, `jwt_key`) are masked too, on top of the name check above; a cache or primary key stays readable. Structs, maps and interfaces held by value load one level deep (12 fields or entries at most), with every field name and map key put through the name check above; an interface shows its concrete type and value under the same rules.
- **Loopback only.** Delve's API can run any code in the process, so Proofstack refuses a `--replay` address that isn't on 127.0.0.1 or ::1 (or `localhost`, when every address it resolves to here is loopback). That doesn't prove where Delve itself listens, so the docs say to bind it, or publish its container port, on loopback only, and never to run a production service under Delve.

## The evidence page

A step with a replay gets a **Replay** button beside its request and response. It opens a step-through view:

- the code, with Go syntax highlighting and the current line marked, scrolled to the stop (HONEY-232);
- the file and line as a link that opens it in the reader's editor (HONEY-234): VS Code by default, or Cursor, a JetBrains IDE or GitHub, picked in an "Open code in" menu and kept in the browser. A run made with `--commit` also links the file on GitHub, when the service's module folder is a checkout of a GitHub repository at that commit. Editor links use the replay's `root`; "Set code folder…" points one service's links at the reader's own checkout;
- the call stack as a breadcrumb (handler › validate › Problems.Err);
- the values in scope as a table of name, type and value (HONEY-235). Structs, maps and slices open as trees, the ones that changed since the last stop are marked with what they were, and Go's own temporaries are hidden behind "Show Go internals";
- Back, Next, Step out, and a slider over all stops; arrow keys move one stop.

A JSON response body or command output shows indented and highlighted, with objects and arrays of four lines or more folded open in a `<details>` (HONEY-233). That view is built when the page is written, so a page with no replay still has no script.

`proofstack replay show` prints each stop's file as a path from the current folder (absolute when it is outside), and on a terminal as a link to the line in the editor named by `PROOFSTACK_EDITOR`: `vscode` (the default), `cursor`, `idea` or `none`.

The page stays one static file: the replay is embedded (capped at 2 MB per page; a bigger one shows the first stops and says the rest is in the JSON file).

## For agents

```
proofstack --json replay show [--run RUN.json] DIR SC-1.2 [--from N --limit M]
```

prints the step's request, its stops (function, file, line, values) and the source lines around them, so an agent can debug a failing step without a person. `proofstack guide` and the verify skill mention it after a failed run.

## Phase 2: the whole chain (built)

Goal: one request followed through every service it reaches, in time order, as one replay. Tested by `examples/replay/chain` on a tea shop, `examples/chaindemo`: an orders service puts each order on a Pulsar topic, and a kitchen reads it and posts the order back as ready.

- **Trace context on every hop.** The services carry a W3C `traceparent` on HTTP requests and in Pulsar message properties (the tea shop uses a 15-line helper; OpenTelemetry's propagator works the same). Proofstack reads only that key and keeps only its trace ID.
- **More entry points.** Besides `ServeHTTP`, a recording starts where module code is handed a message. `--replay-entry SERVICE=REGEX` names those functions by their full name (`kitchen=\.handle$`); a function that matches is armed for the whole run, and each call is a request of kind `message`, with the message's topic and trace ID read from its arguments (`msg.properties["traceparent"]` and `msg.topic` on the Pulsar Go client). A pattern that matches nothing is refused.
- **Trace IDs on HTTP requests.** An HTTP request keeps the trace ID of its `traceparent` header; when it has none and the handler starts a trace in a variable named `traceparent`, it keeps that one, so the first hop of a chain links too.
- **Recording several services at once.** `--replay` takes one `name=address` per service, and `--replay-module` and `--replay-entry` take `SERVICE=` forms. Each service is recorded as in phase 1, each to its own file.
- **Linking.** After the run, requests and messages from that run with the same trace ID become one chain, in time order. The step linked to any of them gets `replay.trace_id` and `replay.chain` in the Run IR: each hop's service, file, request, kind, label and step count.
- **The command line.** `proofstack replay show DIR STEP` lists the hops before the code; `--hop N` shows hop N's code instead.
- **The page.** The Replay view gets a lane per hop, with the service and what started it; the code, the editor and GitHub links, and the call stack follow the hop of the current step, and Next on a hop's last step moves into the next hop's first.
- **What a chain can miss.** A hop is recorded only if its service is free when the call arrives: a call that comes in while the same service is still recording another request runs unrecorded, as in phase 1. In the tea shop, the kitchen's callback to orders can arrive before orders has finished recording the order, so a chain has two or three hops.

Still open: whether Envstack should start every Go service under Delve when a plan asks for a chain replay.

## Later

- **rr mode** for a developer's own Linux machine: record the service under rr, then `dlv replay` for true stepping back, from the same Replay view.
- **Conditional recording:** record only steps that failed, by re-running a failing step with `--replay`.
- **Other languages:** the same model with debugpy (Python) or the Node inspector, if a plan ever needs them.

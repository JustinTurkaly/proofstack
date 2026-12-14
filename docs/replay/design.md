# Design: execution replay (HONEY-228)

Status: phase 1 being built, Dec 14, 2026. Phase 2 is design only.

Pick a step on the evidence page and walk through the Go code that request ran: each line in order, the function and file it was in, and the values it held. An agent reads the same replay as JSON.

1. **Phase 1, one service:** a step-through replay of one Go service for each plan step that called it.
2. **Phase 2, the whole chain:** one request followed through the console, onto Pulsar, into the integration service and out to the mocked ad API, as one timeline.

## The pick: record by stepping Delve, not rr

A spike on Ad Tracer on Dec 14 compared three ways to get a replay.

| | Works in CI | Line by line | Values | Changes the service |
|---|---|---|---|---|
| rr + `dlv replay` | **No** | Yes, forward and back | Yes | No |
| Traces (OpenTelemetry spans, Go execution traces) | Yes | No, one span per function at best | Only what code attaches | Yes, every function |
| **Delve, stepped live** | **Yes** | Yes | Yes | No (built with `-N -l`) |

- **rr can't run where the plans run.** It needs the CPU's hardware performance counters. Claude's sandbox (a Firecracker VM) has none, and a probe workflow on GitHub's `ubuntu-latest` runner (AMD EPYC 9V74, run 49205675581) failed the same way: `Unable to open performance counter with 'perf_event_open'`. rr stays useful on a developer's own Linux box, so it is a later, optional mode, not the base.
- **Traces don't give a walkthrough.** Spans show which functions ran and for how long, not the lines between, and each value has to be added in code by hand. Phase 2 still uses trace *context* to link services together; it doesn't use spans as the replay.
- **Stepping Delve gives a real walkthrough everywhere Linux ptrace works.** Proofstack drives a headless Delve, waits for a request at the HTTP server, and steps through the service's own code one line at a time, saving the function, file, line and values at each stop. The saved steps are the replay: you move forward and back through a recording, while the service itself only ever ran forward.

On Ad Tracer, `POST /v1/advertisers` recorded 87 steps in about one second: the handler, the admin check, JSON decoding, validation, the transaction's closure (called back from `pgx.BeginFunc`), the manager lookup, the `INSERT` with the new advertiser's ID filled in, and the JSON response.

## How a recording is made

```
proofstack run --replay console=127.0.0.1:2345 --replay-module github.com/JustinTurkaly/ad-tracer DIR
```

1. **The service runs under Delve.** It is built with `go build -gcflags=all="-N -l"` (no inlining or optimisation, so every line and value is there) and started with `dlv exec --headless --listen=127.0.0.1:2345 --api-version=2 --accept-multiclient --continue ./console`. Envstack will do this for a service marked `replay: true` (follow-up); until then a script or compose override does it. In a container the service needs `cap_add: [SYS_PTRACE]`.
2. **Proofstack connects before the tests start.** It speaks Delve's JSON-RPC API itself (a small client in `core/replay/dlv`), so Proofstack takes no dependency on Delve's Go packages. It puts a breakpoint on `net/http.serverHandler.ServeHTTP`, which every HTTP request passes through, and on every function in the module.
3. **Each request is followed on its own goroutine.** In the module's code Proofstack steps into each line; in library code (net/http, pgx, the Pulsar client) it steps out. The breakpoints on module functions catch code the library calls back, such as the function passed to `pgx.BeginFunc`. The request ends when `ServeHTTP` returns.
4. **When the tests finish**, Proofstack detaches (the service keeps running), matches each recorded request to the plan step that sent it, writes the replay beside the run and links it from the Run IR.

Only one request is followed at a time. Plan steps run one after another, so that is normally the request that matters. A request that arrives while another is being followed runs normally and is listed as not recorded. Health checks (`/healthz`, `/readyz`, `/livez`, `/metrics` by default) are never followed.

### Matching a request to its plan step

- If the request carries a `Proofstack-Step` header, that names the step. A test can send it on purpose.
- Otherwise Proofstack matches in order: the next unmatched `http` step whose method is the same and whose URL path, with each `{{var}}` read as one path segment, matches the request's path.
- A request that matches no step is kept under "Other requests" for the service, so nothing recorded is hidden.

### Limits

Defaults, each with a flag: 2,000 steps per request, 20 seconds of stepping per request (the service is paused while it is stepped, so a test's HTTP timeout must allow for it), 200 requests per run, values cut at 120 characters, at most 12 fields or items shown per value. A request that hits a limit is kept with what was recorded and marked as cut short, with the reason.

## What is saved

`DIR/.proofstack/replay/SERVICE.json`, schema `proofstack.replay/v1`:

```json
{
  "schema": "proofstack.replay/v1",
  "service": "console",
  "module": "github.com/JustinTurkaly/ad-tracer",
  "requests": [{
    "seq": 1, "step": "SC-1.2", "matched_by": "path",
    "method": "POST", "path": "/v1/advertisers", "started_at": "2026-12-14T03:37:27Z", "duration_ms": 981,
    "stops": [
      {"n": 0, "func": "internal/console/api.(*API).createAdvertiser", "file": "internal/console/api/advertisers.go", "line": 65, "depth": 0,
       "vars": [{"name": "in", "type": "api.advertiserIn", "value": "{Name: \"Spike Co\", Currency: \"USD\", ...}"}]}
    ],
    "truncated": false
  }],
  "sources": {"internal/console/api/advertisers.go": {"first": 30, "lines": ["..."]}},
  "skipped": [{"method": "GET", "path": "/v1/me", "reason": "another request was being recorded"}]
}
```

- Function and file names are relative to the module, so a replay reads the same on any machine.
- `sources` keeps only the lines around the stops, read from the service's source files, so the page can show the code without the repo.
- A `vars` entry lists the step's arguments and locals that are in scope. Values are rendered by Proofstack from Delve's value tree, so masking applies to every field and map key, not to a finished string.

Each Run IR step that has a replay gets a link, so the run stays small:

```json
"replay": {"service": "console", "file": ".proofstack/replay/console.json", "seq": 1, "stops": 87}
```

## Secrets

- **Off by default.** Nothing is recorded without `--replay`.
- **Names:** a variable, field or map key whose name looks secret (password, passwd, secret, token, apikey, api_key, key, auth, authorization, cookie, session, credential, hash, signature, private) has its value replaced with `••••`, the same mask the run uses.
- **Values:** every secret var of the plan (`secret: true` and `PROOFSTACK_VAR_*`) is masked wherever it appears, as in the run and on the pages.
- **Headers are never read** except `Proofstack-Step` and, in phase 2, `traceparent`. Pointers are not followed, apart from one level into the module's own types, so a request's headers, a database pool or a client's config never load.
- **Loopback only.** Delve's API can run any code in the process, so Proofstack refuses a `--replay` address that isn't on 127.0.0.1 or ::1, and the docs say never to run a production service under Delve.

## The evidence page

A step with a replay gets a **Replay** button beside its request and response. It opens a step-through view:

- the code, with the current line highlighted, scrolled to the stop;
- the call stack as a breadcrumb (handler › validate › Problems.Err);
- the values in scope, with the ones that changed since the last stop marked;
- Back, Next, Step out, and a slider over all stops; arrow keys move one stop.

The page stays one static file: the replay is embedded (capped at 2 MB per page; a bigger one shows the first stops and says the rest is in the JSON file).

## For agents

```
proofstack --json replay show [--run RUN.json] DIR SC-1.2 [--from N --limit M]
```

prints the step's request, its stops (function, file, line, values) and the source lines around them, so an agent can debug a failing step without a person. `proofstack guide` and the verify skill mention it after a failed run.

## Phase 2: the whole chain (design only)

Goal: one request followed through every service it reaches, in time order, as one replay.

- **Trace context on every hop.** Ad Tracer carries a W3C `traceparent` on HTTP requests and in Pulsar message properties (OpenTelemetry's propagator, or a 30-line helper). Proofstack reads only that key.
- **More entry points.** Besides `ServeHTTP`, a recording starts where a Pulsar consumer hands a message to module code. A service names its consumer functions with `--replay-entry REGEX`; the recorder reads the message's `traceparent` and topic when one stops there.
- **Recording several services at once.** `--replay` takes one `name=address` per service. Each service is recorded as in phase 1, each to its own file.
- **Linking.** Requests and messages with the same trace ID become one chain, ordered by time, with a hop row between services: HTTP from the plan into console, the Pulsar publish (topic, message ID), the consume in integration, and integration's HTTP call out to the mocked ad API (WireMock shows the request it got, from its own log).
- **The page.** The Replay view gets a lane per service; Next moves across a hop into the next service's first stop.

Two things to settle when phase 2 starts: whether Ad Tracer takes the OpenTelemetry SDK or a small propagation helper, and whether Envstack should start every Go service under Delve when a plan asks for a chain replay.

## Later

- **rr mode** for a developer's own Linux machine: record the service under rr, then `dlv replay` for true stepping back, from the same Replay view.
- **Conditional recording:** record only steps that failed, by re-running a failing step with `--replay`.
- **Other languages:** the same model with debugpy (Python) or the Node inspector, if a plan ever needs them.

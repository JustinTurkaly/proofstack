# Writing a test-format plugin

A plugin adds a test format to Proofstack without changing Proofstack. It is an executable on `PATH` named `proofstack-NAME` (lower-case letters, digits and hyphens). Once it is on `PATH`, `proofstack emit --to NAME` writes a folder with it, and `proofstack read`, `run`, `plan`, `status` and `conformance --format NAME` use it the same way they use the built-in Hurl and curl back ends.

`examples/plugins/pyhttp` is a working plugin in about 200 lines of Python. It passes the conformance suite:

```
PATH="$PATH:$PWD/examples/plugins/pyhttp" proofstack conformance --format pyhttp
```

## The protocol (version 1)

Proofstack runs the plugin once per subcommand. Input, when there is any, is one JSON document on stdin. Output is one JSON document on stdout. Anything on stderr is kept for error messages.

| Subcommand | Arguments | stdin | stdout |
|---|---|---|---|
| `caps` | none | nothing | `{"protocol": 1, "caps": CAPS}` |
| `emit` | none | a Plan IR document | `{"files": [FILE, ...], "gaps": [GAP, ...]}` |
| `parse` | an absolute folder path | nothing | a Plan IR document |
| `run` | an absolute folder path | `{"vars": {"name": "value", ...}}` | a Run IR document |

- **CAPS** lists what the plugin can write and run, using the same names as `core/plan/caps.go`: `kinds` (such as `http`), `subjects` (`status`, `header`, `json`, `text` ...), `ops` (`equals`, `contains`, `exists` ...), and optionally `types`, `captures` and `features` (`not`, `retry`). Claim only what you do: the conformance suite fails a plugin that claims more.
- **FILE** is `{"name": "001-login.py", "content": "...", "exec": true}`. A name must be a plain file name, with no folder in it. Proofstack writes the files; `exec` marks a file executable. Beside them it writes `.proofstack-format`, holding the plugin's name, so `proofstack read`, `run`, `plan` and `status` know which plugin owns the folder; a plugin can't write a file by that name.
- **GAP** is `{"scenario": "SC-1", "step": "SC-1.2", "message": "..."}` for anything in the plan the format can't express. Write what you can and report the rest; never drop a step without a gap.
- **parse** reads the folder `emit` wrote, after a person may have edited it, and returns the plan it holds (`"schema": "proofstack.plan/v1"`). Native files are the source of truth, so parse must reflect edits or refuse them with a clear error, not return the old plan.
- **run** runs the folder and returns a Run IR report (`"schema": "proofstack.run/v1"`). The report must add up: Proofstack checks it with the same rules as `proofstack validate`, such as each scenario's status matching its steps and the summary matching the scenarios. Proofstack resolves `vars` the same way as for the built-ins (the vars file, the plan's defaults, `PROOFSTACK_VAR_<name>` from the environment) and masks the secret ones, and anything that looks like a token, everywhere in the report you return. Don't write secret values into the files you emit: the plan you are given may hold them. A step's `attachments` (such as a screenshot) give a `path` relative to the test folder; the evidence page puts a PNG, JPEG, GIF or WebP picture of up to 5 MB from inside that folder into the page, and only names any other file.

The schemas for both documents are in `schema/`.

`proofstack-playwright` also answers `record`, which is not part of protocol 1: Proofstack calls it to film the evidence page for `run --record` (stdin `{"page", "out", "width", "height", "actions"}`, stdout `{"frames": [{"file", "ms"}]}`, exit 3 when the browser is missing). `PROOFSTACK_RECORDER` names another program that does the same.

A browser plugin can also film its own run. With `run --record`, Proofstack sets two variables while `run` runs: `PROOFSTACK_RECORD_DIR`, an empty folder for screenshots, and `PROOFSTACK_SECRET_VARS`, a JSON array of the names of the secret variables (the plugin has their values already). After each step, write a PNG into the folder and append a line to `frames.jsonl` there: `{"scenario", "step", "status", "file", "caption", "masked"}`, where `file` is a plain file name in that folder. Cover every secret value before each screenshot and in each caption. Proofstack makes one clip per scenario, in the order of the lines. When the folder holds no `frames.jsonl`, Proofstack films the evidence page instead.

## Exit codes and errors

- Exit 0 with one JSON document on stdout: success. A run whose tests failed still exits 0; the failures are in the report.
- Exit 3: a tool the plugin needs is missing (such as `node` or a browser). Say which on stderr. Proofstack passes it on as its own exit code 3, so an agent can tell "install this" apart from "the tests failed". (If the interpreter your plugin runs on is itself missing, the shell exits 127 instead, which Proofstack reports as a failure.)
- Any other exit, or output that isn't the expected JSON: a failure. Proofstack names the plugin, the subcommand and the last lines of stderr.

Proofstack rejects JSON with fields it doesn't know, and more than one document on stdout, so a typo in a field name fails loudly rather than being ignored. `caps` must answer within 10 seconds.

## Names and precedence

A built-in format always wins over a plugin with the same name, so a plugin can't replace `hurl` or `curl`. `proofstack formats` lists every format it can see, where each comes from and how many claims it makes, and marks a plugin that a built-in hides or that fails its `caps` call.

If two folders on `PATH` hold the same plugin, the first one wins, the same as for any command.

## A real one

`adapters/playwright` is a full plugin in TypeScript: browser steps written as Playwright tests, read back after edits, and run in Chromium with a screenshot of the step that stopped each failing test. It passes the conformance suite in CI.

## Holding a plugin to the bar

Run `proofstack conformance --format NAME`. It emits the kitchen-sink scenarios your caps cover, reads them back, runs them against a mock API once expecting every check to pass and once expecting every check to fail, and confirms each claim only when a scenario using it held up. Add it to your plugin's own CI.

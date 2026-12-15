---
name: stack-up
description: Bring a repo's Envstack stack up and confirm every part and surface is healthy before any test runs. Use when someone asks to start the environment, run the stack, get the app running locally, or before running a Proofstack plan against a live stack.
allowed-tools: Bash(envstack:*), Read
---

# Stack up: start it, prove it's healthy, then test

Envstack explains itself, so read what it prints. Every command takes `--json` and prints one JSON document; errors are `{"error":{"code","message","fix"}}`, so do what `fix` says. Exit codes: 0 ok, 1 unhealthy, 2 bad input, 3 a tool is missing.

1. Check the machine and the stack file first. This starts nothing:

   ```sh
   envstack doctor --json
   envstack up --dry-run --json
   ```

   If doctor fails a tool or a variable, stop and say which one and its fix. A missing secret is for a person to set; never write a secret value into a file. If there is no `envstack.yaml`, the repo isn't set up for Envstack yet: use the stack-onboard skill if the plugin has it, and otherwise stop and say so.

2. Start it, or only what one plan or profile needs (`--requires` takes a YAML or JSON file holding a plan's `requires` block):

   ```sh
   envstack up --json
   envstack up --requires requires.yaml --json
   envstack up --profile <profile> --json
   ```

   Running it again is safe: dependency containers that are already up are kept, and host services are rebuilt and started again. `envstack profiles --json` lists the profiles, and `envstack plan --profile <profile> --json` shows what would run and in which mode without starting anything.

3. Read the report. The top-level `healthy` must be true. Each entry in `dependencies` and `services` has a `state`: `healthy`, `completed` (a job that finished), `running` and `stubbed` are fine; `failed`, `not_started` and `stopped` are not, and that part's `fix`, `log_tail`, `expected` and `actual` say why, while `blocked_by` names the part it waits on, so fix that part first. Each entry in `surfaces` must have `state` `healthy`; a failed surface has its `fix`, and the check that failed is in its `checks` list with `expected` and `actual`. If the cause isn't plain from the report, use the stack-debug skill. Don't run tests against a stack that isn't healthy.

4. Confirm again just before testing, and hand the vars to Proofstack:

   ```sh
   envstack health --json
   envstack env --format dotenv
   envstack status --json
   ```

   Run plans through `envstack exec -- proofstack run ...`, so the plan gets the stack's vars and pinned tools; the verify skill covers the run itself.

5. After a code change to one service, restart just that service; between plans, go back to the dataset; when you're done, stop it:

   ```sh
   envstack restart <service> --json
   envstack reset --json
   envstack down --json
   ```

Report in one line what came up and how long it took, for example "Healthy in 21 s: 3 dependencies, 2 services, 2 surfaces, dataset two_users loaded".

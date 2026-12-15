---
name: stack-onboard
description: Set Envstack up in a repo that has never used it, keep fixing the setup until the stack is healthy, and hand it over on a branch as a pull request. Use when someone asks to onboard a repo to Envstack, add Envstack to a project, or set up the test environment for a new repo.
allowed-tools: Bash(envstack:*), Read, Write, Edit, Grep, Glob
---

# Stack onboard: from nothing to a healthy stack, as a pull request

You build the setup from what the repo already has, and you change only Envstack's own files: `envstack.yaml`, a compose file that `init` drafted in this run, mock mappings, seed files, factories, datasets and one section of `CLAUDE.md`. Never change the repo's own code or a compose file it already had, never edit a file Envstack writes on every run (anything under `.envstack/`), never commit to the default branch, and never write a secret value into a file.

1. Make a branch with your own git tools (for example `envstack-onboard`) before you write anything, then check the machine:

   ```sh
   envstack doctor --json
   ```

   If doctor fails a tool, stop and report its fix. If the repo already has an `envstack.yaml`, it's onboarded: use the stack-up skill instead.

2. Read the repo and draft the stack file:

   ```sh
   envstack guide
   envstack init --json
   envstack schema stack
   ```

   `init` writes `envstack.yaml` (and `compose.yaml` when the repo had no compose file; `new_compose` says so) and lists what it read in `found`, what it guessed in `guesses` and what it couldn't settle in `couldnt`, each with the file and line behind it. Check every guess against that file and settle every `couldnt` entry: `go:` for Go main packages and `command:` for other services (a Makefile target, a Node script), `needs`, `config` blocks that point a service's config file at the dependencies, and a `ready` check per service. A secret stays a `${env.NAME}` reference. Then check the file:

   ```sh
   envstack lint --json
   envstack up --dry-run --json
   ```

3. Try, read the first failure, fix it, try again:

   ```sh
   envstack up --json
   envstack logs <part> --tail 200 --json
   ```

   The first failure is the first part whose `state` is `failed` or `not_started` with an empty `blocked_by`, or else the first surface whose `state` is `failed` (its failed check is in `checks`). Do what its `fix` says, in Envstack's own files only, and run `up` again. Stop after 8 tries.

   Stop at once, without using your tries, when the fix belongs to someone else:

   - **The repo's code or its own compose file:** say exactly which change it needs and why. Don't make it; the stack-debug skill may, onboarding doesn't.
   - **A variable only a person can set,** such as an API key: name the variable and where the code reads it.

4. When the report's `healthy` is true, fill in the rest:

   - A surface for each public surface (the UI and each public API, not internal services or mocks), each with a check that proves it does real work, not only `/health`.
   - One profile per service under test.
   - Starter factories drafted from the live schemas, trimmed to the tables the services use (see the stack-data skill).

   ```sh
   envstack data infer --json
   envstack data lint --json
   envstack profiles --json
   envstack up --json
   ```

5. Add a short **Envstack and Proofstack** section to the repo's `CLAUDE.md` (create the file if it's missing) with this repo's real commands and paths: the up command, the health command, how to run each plan (`envstack exec -- proofstack run <plan-folder>`), where the evidence page goes, and the down command.

6. Follow that section once, end to end, on one plan: up, health, run, down. Then show the evidence page still exists after the stack is down.

   ```sh
   envstack health --json
   envstack exec -- proofstack run --html <evidence-file> <plan-folder>
   envstack down --json
   envstack status --json
   ```

7. Commit to the branch and open a pull request with your own tools. Its description lists each file you wrote and why, the last health report (healthy, took, every part's state), the variables a person still has to set, the CLAUDE.md run and where its evidence is, and anything you couldn't get working.

If the stack isn't healthy after 8 tries, keep what you have on the branch, open the pull request as a draft, and report the first failing part, its last log lines and every fix you tried with what happened.

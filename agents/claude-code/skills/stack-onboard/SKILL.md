---
name: stack-onboard
description: Set Envstack up in a repo that has never used it, keep fixing the setup until the stack is healthy, and hand it over on a branch as a pull request. Use when someone asks to onboard a repo to Envstack, add Envstack to a project, or set up the test environment for a new repo.
allowed-tools: Bash(envstack:*), Bash(proofstack:*), Bash(git:*), Bash(gh:*), Read, Write, Edit, Grep, Glob
---

# Stack onboard: from nothing to a healthy stack, as a pull request

You build the setup from what the repo already has, and you change only Envstack's own files: `envstack.yaml`, mock mappings, seed files, factories, datasets and one section of `CLAUDE.md`. Never change the repo's own code or a compose file it already had, never edit a file Envstack writes on every run (anything under `.envstack/`), never commit to the default branch, and never write a secret value into a file.

1. If the repo already has an `envstack.yaml`, it's onboarded: use the stack-up skill instead. Otherwise make a branch with your own git tools (for example `envstack-onboard`) before you write anything, then check the machine:

   ```sh
   envstack doctor --json
   ```

   If doctor fails a tool, stop and report its fix.

2. Read the repo and draft the stack file:

   ```sh
   envstack guide
   envstack init --json
   envstack schema stack
   ```

   Before `init`, ask the person which look Proofstack's evidence pages should have: `default` (dark), `light` (also prints cleanly), `compact`, or their own `.css` file. Pass the answer as `--evidence-style NAME`; `init` saves it in `proofstack.config.json` for the whole repo, so CI and teammates get the same pages. If they don't mind, leave the flag out. They can change it later with Proofstack's `style use` command.

   `init` writes `envstack.yaml` (a repo with no compose file gets its dependencies drafted as presets) and lists what it read in `found`, what it guessed in `guesses` and what it couldn't settle in `couldnt`, each with the file and line behind it where it has one. Check every guess against that file and settle every `couldnt` entry: `go:` for Go main packages and `command:` for other services (a Makefile target, a Node script, or the repo's own run script when it already starts a service a special way, such as under a debugger), `needs`, `config` blocks that point a service's config file at the dependencies, and a `ready` check per service. `init` names the stack after the folder, so if the repo's CI or scripts already use a Compose project or stack name, use that name. A secret stays a `${env.NAME}` reference. A `couldnt` entry or lint warning that asks for a change to the repo's code or its own compose file isn't yours to make: list it in the pull request as a needed change. Use `wait: completed` only for a container that runs once and exits. Then check the file:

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

   - A surface for each public surface (the UI and each public API, not internal services or mocks), each with a check that proves it does real work, not only `/health`. A check that needs a header, a body or a sign-in goes in a `.hurl` file named by `hurl:`. If a service has no route but `/health`, keep that check and say so in the pull request.
   - One profile per service under test.
   - Starter factories drafted from the live schemas, trimmed to the tables the services use (see the stack-data skill).
   - Every variable the repo's plans use (read each plan's `vars`) comes from an `outputs:` value, or is listed in the pull request as one a person sets.

   ```sh
   envstack data infer --json
   envstack data lint --json
   envstack profiles --json
   envstack up --json
   ```

5. Add a short **Envstack and Proofstack** section to the repo's `CLAUDE.md` (create the file if it's missing) with this repo's real commands and paths: the up command, the health command, how to run each plan (`envstack exec -- proofstack run -o <run-file> <plan-folder>`, with the run file outside the repo), where the evidence page goes, and the down command.

6. Follow that section once, end to end, on one plan: up, health, run, down. Then show the evidence page still exists after the stack is down. Write the run file and the evidence page outside the repo, so run output never gets committed.

   If the repo has no plans, skip the run and say so in the pull request. If the plan is Hurl and doctor warned that Hurl is missing, read the plan into JSON, write a curl copy of it outside the repo and run that copy; say in the pull request that you did.

   ```sh
   envstack health --json
   envstack exec -- proofstack run -o <run-file> --html <evidence-file> <plan-folder>
   envstack down --json
   envstack status --json
   ```

7. Commit to the branch and open a pull request with your own tools. Its description lists each file you wrote and why, the last health report (healthy, `took_ms`, every part's state), the variables a person still has to set, the CLAUDE.md run and where its evidence is, and anything you couldn't get working.

If you stopped at once in step 3, or the stack isn't healthy after 8 tries, keep what you have on the branch, open the pull request as a draft, and report the first failing part, its last log lines, the change it needs from someone else if any, and every fix you tried with what happened.

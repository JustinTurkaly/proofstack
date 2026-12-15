---
name: stack-debug
description: When an Envstack health check or a test against the stack fails, find the cause from the report and the failing part's logs, fix it, and try again, up to a cap. Use when envstack up or health is unhealthy, a service won't start, a surface check fails, or a Proofstack run fails because of the environment.
allowed-tools: Bash(envstack:*), Read, Edit, Write, Grep, Glob
---

# Stack debug: read, fix the cause, try again

Fix the cause, not the check. Don't loosen a health check, a `ready` probe or a surface to make it pass, and never write a secret value into a file.

1. Get the current report and find the first failure:

   ```sh
   envstack health --json
   envstack status --json
   ```

   Work on one part at a time, starting with the first one that fails whose `blocked_by` is empty: a part that waits on a broken one fails too, and fixing the first often fixes the rest. For a dependency or service, read its `state`, `check`, `expected`, `actual`, `exit_code` and `fix`; for a surface, read its `fix` and the failed entry in its `checks` list.

2. Read that part's log, for a container and a host service alike:

   ```sh
   envstack logs <part> --tail 200 --json
   envstack config show <service> --diff --json
   ```

   `config show --diff` shows what Envstack changed in the service's config file, which is where a wrong host, port or database name usually hides.

3. Fix it where the cause is:

   - **The service's code:** a crash, a bad migration, a wrong route. Change the code, then `envstack restart <service> --json`.
   - **The repo's compose file:** a wrong image, port or health check on a dependency. Change it, then `envstack up --json`.
   - **The stack file (`envstack.yaml`):** a wrong `needs`, `ready` check, config key, surface or port. Run `envstack up --dry-run --json` to check it, then `envstack up --json`. Don't edit `.envstack/<instance>/compose.override.yaml`: `up` writes it again from the stack file.
   - **Data:** a factory that no longer fits the schema (`envstack data lint --json` says which field) or a dataset that won't load (`envstack data load <dataset> --json` says which record); see the stack-data skill.
   - **Something only a person can fix:** a missing API key or other secret, a tool to install, Docker not running and not startable. Stop at once and say exactly what's needed; don't spend tries on it.

4. Check it again:

   ```sh
   envstack health --json
   ```

   Stop after 5 tries that still fail, or sooner if two tries fail the same way after different fixes. Report the part that still fails, its last log lines, and each fix you tried with what happened. Don't leave half-made changes you can't explain: list every file you changed.

5. If a Proofstack step failed and the stack is now healthy, run the plan again (see the verify skill). If the step still fails with a healthy stack, the cause is in the code or the test, not the environment.

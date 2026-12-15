# Envstack session start hook

A Claude Code session should open with the repo's stack already running. `envstack hook session-start` runs the doctor's checks, keeps the instance when it is up and healthy or starts it, and prints a short summary that the session reads. It never fails the session. The Claude Code plugin ships it as a SessionStart hook, and `envstack hook install` (which `envstack init` runs) adds it to a repo's own settings. This plan runs the paths that need no Docker, against the doctor plan's small stack file that needs one secret.

## Requirements

- **REQ-1** When the session start hook runs and a doctor check that the start depends on fails, the envstack CLI shall start nothing, name each failed check with its fix, and exit 0.
- **REQ-2** While ENVSTACK_SESSION_START is off, the envstack CLI shall skip the hook and exit 0.
- **REQ-3** While ENVSTACK_SESSION_START is doctor, the envstack CLI shall run the doctor's checks, start nothing, and exit 0.
- **REQ-4** When the session start hook runs where there is no stack file, the envstack CLI shall start nothing, point at envstack init, and exit 0.
- **REQ-5** When hook install runs, the envstack CLI shall add the SessionStart hook to the repo's .claude/settings.json, keep every other setting, and change nothing when the hook is already there.
- **REQ-6** The Claude Code plugin shall ship a SessionStart hook that runs the session start script with a timeout.

## Scenarios

### SC-1 A missing secret is named and nothing starts

Covers: REQ-1

- Given the secret the stack file needs is not set
- When the session start hook runs on the stack file
- Then it exits 0, reports not_started and names the secret
- When the session start hook runs as text
- Then the summary says the stack isn't running and gives the fix

### SC-2 The hook can be turned off or kept to the checks

Covers: REQ-2, REQ-3

- When the session start hook runs with ENVSTACK_SESSION_START set to off
- Then it exits 0 and reports skipped
- When it runs with ENVSTACK_SESSION_START set to doctor and the secret set
- Then it exits 0, reports checked and includes the doctor's checks

### SC-3 A repo with no stack file gets a pointer, not an error

Covers: REQ-4

- When the session start hook runs in a folder with no stack file
- Then it exits 0, reports no_stack and points at envstack init

### SC-4 hook install adds the hook once and keeps the rest

Covers: REQ-5

- Given a repo whose settings already allow a command
- When I run envstack hook install twice
- Then the first run adds the hook and keeps the permission, and the second changes nothing

### SC-5 The plugin ships the hook

Covers: REQ-6

- When I read the plugin's hooks file
- Then it has one SessionStart command that runs the session start script with a timeout

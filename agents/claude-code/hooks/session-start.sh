#!/bin/sh
# Gets a Claude Code session's stack ready when it opens: runs
# envstack hook session-start, which checks the machine, keeps the stack
# when it's up and healthy or starts it, and prints a short summary for
# the session. It never fails the session: every path exits 0.
#
# Turn it off with ENVSTACK_SESSION_START=off, or run the checks only
# with ENVSTACK_SESSION_START=doctor.

case "${ENVSTACK_SESSION_START:-}" in
  off|OFF|0|false|no) exit 0 ;;
esac
cd "${CLAUDE_PROJECT_DIR:-.}" 2>/dev/null || exit 0

# Only repos with a stack file have anything to start.
[ -f "${ENVSTACK_FILE:-envstack.yaml}" ] || exit 0

# A repo whose own settings already run the hook (envstack init adds it)
# gets it once, from there.
if grep -qs 'envstack hook session-start' .claude/settings.json .claude/settings.local.json; then
  exit 0
fi

if ! command -v envstack >/dev/null 2>&1; then
  echo "envstack isn't installed, so the stack wasn't started. Install it: go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest"
  exit 0
fi
envstack hook session-start 2>/dev/null
exit 0

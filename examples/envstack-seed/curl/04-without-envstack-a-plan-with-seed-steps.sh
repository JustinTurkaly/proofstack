#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Without envstack a plan with seed steps stops before its first step
# plan: {"id":"SC-4","title":"Without envstack a plan with seed steps stops before its first step","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run a seeded plan with no envstack on PATH
# plan: {"id":"SC-4.1","kind":"cli","name":"Run a seeded plan with no envstack on PATH","covers":["REQ-5"],"cli":{"command":"sh","args":["-c","ps=$(command -v proofstack); es=$(dirname \"$(command -v envstack)\"); p=$(printf %s \"$PATH\" | tr : '\\n' | grep -vx \"$es\" | paste -sd: -); rm -rf /tmp/envstack-seed-none /tmp/envstack-seed-ran && cp -r examples/envstack-seed/fixtures/no-envstack /tmp/envstack-seed-none && PATH=\"$p\" \"$ps\" --json run /tmp/envstack-seed-none; code=$?; test -e /tmp/envstack-seed-ran || echo no step ran >&2; exit $code"]},"expect":[{"subject":"exit_code","op":"equals","value":3},{"subject":"json","path":"$.error.message","op":"contains","value":"envstack isn't on PATH, so no step ran"},{"subject":"json","path":"$.error.fix","op":"contains","value":"go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest"},{"subject":"stderr","op":"contains","value":"no step ran"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'ps=$(command -v proofstack); es=$(dirname "$(command -v envstack)"); p=$(printf %s "$PATH" | tr : '\''\n'\'' | grep -vx "$es" | paste -sd: -); rm -rf /tmp/envstack-seed-none /tmp/envstack-seed-ran && cp -r examples/envstack-seed/fixtures/no-envstack /tmp/envstack-seed-none && PATH="$p" "$ps" --json run /tmp/envstack-seed-none; code=$?; test -e /tmp/envstack-seed-ran || echo no step ran >&2; exit $code'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '3'
	ps_expect json '.error.message' contains '"envstack isn'\''t on PATH, so no step ran"'
	ps_expect json '.error.fix' contains '"go install github.com/JustinTurkaly/proofstack/cmd/envstack@latest"'
	ps_expect stderr '' contains '"no step ran"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

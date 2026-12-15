#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A repo with no stack file gets a pointer, not an error
# plan: {"id":"SC-3","title":"A repo with no stack file gets a pointer, not an error","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run the hook in an empty folder
# plan: {"id":"SC-3.1","kind":"cli","name":"Run the hook in an empty folder","cli":{"command":"bash","args":["-c","d=$(mktemp -d) && cd \"$d\" && env -u ENVSTACK_SESSION_START -u ENVSTACK_FILE envstack hook session-start --json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.state","op":"equals","value":"no_stack"},{"subject":"json","path":"$.next[0]","op":"contains","value":"envstack init"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cd "$d" && env -u ENVSTACK_SESSION_START -u ENVSTACK_FILE envstack hook session-start --json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.state' equals '"no_stack"'
	ps_expect json '.next[0]' contains '"envstack init"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 With no stack file only the tools are checked
# plan: {"id":"SC-3","title":"With no stack file only the tools are checked","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run doctor in an empty folder
# plan: {"id":"SC-3.1","kind":"cli","name":"Run doctor in an empty folder","cli":{"command":"bash","args":["-c","d=$(mktemp -d) && cd \"$d\" && envstack doctor --json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.failed","op":"equals","value":0},{"subject":"json","path":"$.checks[0].id","op":"equals","value":"stack-file"},{"subject":"json","path":"$.checks[0].status","op":"equals","value":"warn"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cd "$d" && envstack doctor --json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.failed' equals '0'
	ps_expect json '.checks[0].id' equals '"stack-file"'
	ps_expect json '.checks[0].status' equals '"warn"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

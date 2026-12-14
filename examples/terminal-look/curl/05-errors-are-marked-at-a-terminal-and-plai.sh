#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Errors are marked at a terminal and plain elsewhere
# plan: {"id":"SC-5","title":"Errors are marked at a terminal and plain elsewhere","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Run an unknown proofstack command through a pipe
# plan: {"id":"SC-5.1","kind":"cli","name":"Run an unknown proofstack command through a pipe","cli":{"command":"proofstack","args":["not-a-command"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stderr","op":"starts_with","value":"proofstack: "},{"subject":"stderr","op":"contains","value":"\n  fix: "},{"subject":"stderr","op":"contains","value":"\u001b","not":true}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'not-a-command'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stderr '' starts_with '"proofstack: "'
	ps_expect stderr '' contains '"\n  fix: "'
	ps_expect --not stderr '' contains '"\u001b"'
}

# step: SC-5.2 Run an unknown envstack command with FORCE_COLOR set
# plan: {"id":"SC-5.2","kind":"cli","name":"Run an unknown envstack command with FORCE_COLOR set","cli":{"command":"envstack","args":["not-a-command"],"env":[{"name":"FORCE_COLOR","value":"1"},{"name":"NO_COLOR","value":""}]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stderr","op":"contains","value":"✗"},{"subject":"stderr","op":"contains","value":"fix:"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'not-a-command' \
		--env 'FORCE_COLOR=1' \
		--env 'NO_COLOR='
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stderr '' contains '"✗"'
	ps_expect stderr '' contains '"fix:"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

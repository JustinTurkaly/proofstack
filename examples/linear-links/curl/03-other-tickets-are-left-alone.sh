#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Other tickets are left alone
# plan: {"id":"SC-3","title":"Other tickets are left alone","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Publish only another ticket's plan
# plan: {"id":"SC-3.1","kind":"cli","name":"Publish only another ticket's plan","cli":{"command":"tools/linear-links/test.sh","args":["others"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"linear-links others: ok"}]}
step_1() {
	ps_cli 'tools/linear-links/test.sh' \
		--arg 'others'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"linear-links others: ok"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

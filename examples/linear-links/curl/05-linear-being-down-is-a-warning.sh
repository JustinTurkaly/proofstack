#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Linear being down is a warning
# plan: {"id":"SC-5","title":"Linear being down is a warning","covers":["REQ-5","REQ-7","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Publish while Linear is down
# plan: {"id":"SC-5.1","kind":"cli","name":"Publish while Linear is down","cli":{"command":"tools/linear-links/test.sh","args":["down"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"linear-links down: ok"}]}
step_1() {
	ps_cli 'tools/linear-links/test.sh' \
		--arg 'down'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"linear-links down: ok"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

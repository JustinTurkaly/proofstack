#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 A real failure still fails
# plan: {"id":"SC-5","title":"A real failure still fails","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Set up when the create fails
# plan: {"id":"SC-5.1","kind":"cli","name":"Set up when the create fails","cli":{"command":"tools/pages-project/test.sh","args":["broken"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project broken: ok"}]}
step_1() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'broken'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project broken: ok"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

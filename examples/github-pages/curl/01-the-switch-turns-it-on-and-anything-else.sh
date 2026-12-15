#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The switch turns it on, and anything else leaves it off
# plan: {"id":"SC-1","title":"The switch turns it on, and anything else leaves it off","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Try the switch's values
# plan: {"id":"SC-1.1","kind":"cli","name":"Try the switch's values","cli":{"command":"tools/github-pages/test.sh","args":["switch"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages switch: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'switch'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages switch: ok"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

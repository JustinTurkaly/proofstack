#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-7 One comment, updated
# plan: {"id":"SC-7","title":"One comment, updated","covers":["REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-7.1 Add the comment, then update it
# plan: {"id":"SC-7.1","kind":"cli","name":"Add the comment, then update it","cli":{"command":"tools/github-pages/test.sh","args":["comment"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages comment: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'comment'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages comment: ok"'
}

ps_run step_1 'SC-7.1' 0 0 || exit 1

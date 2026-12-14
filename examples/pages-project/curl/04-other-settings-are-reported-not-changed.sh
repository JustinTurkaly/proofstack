#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Other settings are reported, not changed
# plan: {"id":"SC-4","title":"Other settings are reported, not changed","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Set up a project with another production branch
# plan: {"id":"SC-4.1","kind":"cli","name":"Set up a project with another production branch","cli":{"command":"tools/pages-project/test.sh","args":["other-branch"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project other-branch: ok"}]}
step_1() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'other-branch'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project other-branch: ok"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

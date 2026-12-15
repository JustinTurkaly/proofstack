#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Another site on the branch is left alone
# plan: {"id":"SC-4","title":"Another site on the branch is left alone","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Publish into a branch with a docs site
# plan: {"id":"SC-4.1","kind":"cli","name":"Publish into a branch with a docs site","cli":{"command":"tools/github-pages/test.sh","args":["existing"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages existing: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'existing'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages existing: ok"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

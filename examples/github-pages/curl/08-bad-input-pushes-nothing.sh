#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-8 Bad input pushes nothing
# plan: {"id":"SC-8","title":"Bad input pushes nothing","covers":["REQ-10"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-8.1 Give bad input
# plan: {"id":"SC-8.1","kind":"cli","name":"Give bad input","cli":{"command":"tools/github-pages/test.sh","args":["bad-input"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages bad-input: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'bad-input'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages bad-input: ok"'
}

# step: SC-8.2 Publish when the open PRs can't be listed
# plan: {"id":"SC-8.2","kind":"cli","name":"Publish when the open PRs can't be listed","cli":{"command":"tools/github-pages/test.sh","args":["no-list"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages no-list: ok"}]}
step_2() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'no-list'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages no-list: ok"'
}

ps_run step_1 'SC-8.1' 0 0 || exit 1
ps_run step_2 'SC-8.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A PR's pages land in their own folder
# plan: {"id":"SC-2","title":"A PR's pages land in their own folder","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Publish a PR to a repo with no Pages branch
# plan: {"id":"SC-2.1","kind":"cli","name":"Publish a PR to a repo with no Pages branch","cli":{"command":"tools/github-pages/test.sh","args":["first"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages first: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'first'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages first: ok"'
}

# step: SC-2.2 Publish the PR again, then another
# plan: {"id":"SC-2.2","kind":"cli","name":"Publish the PR again, then another","cli":{"command":"tools/github-pages/test.sh","args":["again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages again: ok"}]}
step_2() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages again: ok"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

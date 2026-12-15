#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Closed PRs lose their folders
# plan: {"id":"SC-3","title":"Closed PRs lose their folders","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Close PRs and publish another
# plan: {"id":"SC-3.1","kind":"cli","name":"Close PRs and publish another","cli":{"command":"tools/github-pages/test.sh","args":["closed"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages closed: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'closed'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages closed: ok"'
}

# step: SC-3.2 Publish more PRs than the keep limit
# plan: {"id":"SC-3.2","kind":"cli","name":"Publish more PRs than the keep limit","cli":{"command":"tools/github-pages/test.sh","args":["keep"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages keep: ok"}]}
step_2() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'keep'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages keep: ok"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

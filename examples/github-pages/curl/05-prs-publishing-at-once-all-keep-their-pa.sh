#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 PRs publishing at once all keep their pages
# plan: {"id":"SC-5","title":"PRs publishing at once all keep their pages","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Publish two PRs at once
# plan: {"id":"SC-5.1","kind":"cli","name":"Publish two PRs at once","cli":{"command":"tools/github-pages/test.sh","args":["together"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages together: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'together'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages together: ok"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

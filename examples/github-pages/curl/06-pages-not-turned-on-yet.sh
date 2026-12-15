#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 Pages not turned on yet
# plan: {"id":"SC-6","title":"Pages not turned on yet","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Publish when Pages isn't serving the branch
# plan: {"id":"SC-6.1","kind":"cli","name":"Publish when Pages isn't serving the branch","cli":{"command":"tools/github-pages/test.sh","args":["no-site"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"github-pages no-site: ok"}]}
step_1() {
	ps_cli 'tools/github-pages/test.sh' \
		--arg 'no-site'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"github-pages no-site: ok"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1

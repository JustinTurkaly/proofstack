#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 An existing project needs no create call
# plan: {"id":"SC-2","title":"An existing project needs no create call","covers":["REQ-2","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Set up a project that exists
# plan: {"id":"SC-2.1","kind":"cli","name":"Set up a project that exists","cli":{"command":"tools/pages-project/test.sh","args":["exists"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project exists: ok"}]}
step_1() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'exists'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project exists: ok"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

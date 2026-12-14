#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A missing project is created
# plan: {"id":"SC-1","title":"A missing project is created","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Set up a missing project
# plan: {"id":"SC-1.1","kind":"cli","name":"Set up a missing project","cli":{"command":"tools/pages-project/test.sh","args":["missing"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project missing: ok"}]}
step_1() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'missing'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project missing: ok"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

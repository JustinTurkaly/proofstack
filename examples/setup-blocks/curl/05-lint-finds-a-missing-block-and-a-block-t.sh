#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Lint finds a missing block and a block that runs itself
# plan: {"id":"SC-5","title":"Lint finds a missing block and a block that runs itself","covers":["REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Lint a plan with a missing block
# plan: {"id":"SC-5.1","kind":"cli","name":"Lint a plan with a missing block","cli":{"command":"examples/setup-blocks/check.sh","args":["lint-missing"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"setup-blocks lint-missing: ok"}]}
step_1() {
	ps_cli 'examples/setup-blocks/check.sh' \
		--arg 'lint-missing'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"setup-blocks lint-missing: ok"'
}

# step: SC-5.2 Lint a plan whose block runs itself
# plan: {"id":"SC-5.2","kind":"cli","name":"Lint a plan whose block runs itself","cli":{"command":"examples/setup-blocks/check.sh","args":["lint-self"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"setup-blocks lint-self: ok"}]}
step_2() {
	ps_cli 'examples/setup-blocks/check.sh' \
		--arg 'lint-self'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"setup-blocks lint-self: ok"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

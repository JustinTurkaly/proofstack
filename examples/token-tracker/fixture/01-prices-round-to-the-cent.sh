#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Prices round to the cent
# plan: {"id":"SC-1","title":"Prices round to the cent","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Round a price
# plan: {"id":"SC-1.1","kind":"cli","name":"Round a price","cli":{"command":"sh","args":["-c","echo 'total: 10.50'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"total: 10.50"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'echo '\''total: 10.50'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"total: 10.50"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

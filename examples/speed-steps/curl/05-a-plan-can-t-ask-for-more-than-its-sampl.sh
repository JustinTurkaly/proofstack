#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 A plan can't ask for more than its samples show
# plan: {"id":"SC-5","title":"A plan can't ask for more than its samples show","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Validate a plan with three mistakes
# plan: {"id":"SC-5.1","kind":"cli","name":"Validate a plan with three mistakes","cli":{"command":"sh","args":["-c","proofstack validate examples/speed-steps/fixtures/bad.json 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"needs 100 samples in a round to mean anything, and the step takes 20"},{"subject":"stdout","op":"contains","value":"is even, so there is no middle round to judge"},{"subject":"stdout","op":"contains","value":"is empty, so nothing would fail when it gets slow"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack validate examples/speed-steps/fixtures/bad.json 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"needs 100 samples in a round to mean anything, and the step takes 20"'
	ps_expect stdout '' contains '"is even, so there is no middle round to judge"'
	ps_expect stdout '' contains '"is empty, so nothing would fail when it gets slow"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

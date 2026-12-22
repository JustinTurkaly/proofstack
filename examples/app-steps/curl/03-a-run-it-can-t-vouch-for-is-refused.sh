#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A run it can't vouch for is refused
# plan: {"id":"SC-3","title":"A run it can't vouch for is refused","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run with no results
# plan: {"id":"SC-3.1","kind":"cli","name":"Run with no results","cli":{"command":"sh","args":["-c","proofstack run -o /tmp/app-none.json examples/app-steps/app/TallyUITests 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"no results to read"},{"subject":"stdout","op":"contains","value":"export-results.sh"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack run -o /tmp/app-none.json examples/app-steps/app/TallyUITests 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"no results to read"'
	ps_expect stdout '' contains '"export-results.sh"'
}

# step: SC-3.2 Prove another commit with these results
# plan: {"id":"SC-3.2","kind":"cli","name":"Prove another commit with these results","cli":{"command":"sh","args":["-c","proofstack run --commit 1111111 -o /tmp/app-other.json examples/app-steps/fixtures/passed 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"the results are from commit 3290000"},{"subject":"stdout","op":"contains","value":"not 1111111"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack run --commit 1111111 -o /tmp/app-other.json examples/app-steps/fixtures/passed 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"the results are from commit 3290000"'
	ps_expect stdout '' contains '"not 1111111"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

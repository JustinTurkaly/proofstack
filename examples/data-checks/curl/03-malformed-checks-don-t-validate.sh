#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Malformed checks don't validate
# plan: {"id":"SC-3","title":"Malformed checks don't validate","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Validate the malformed checks
# plan: {"id":"SC-3.1","kind":"cli","name":"Validate the malformed checks","covers":["REQ-5"],"cli":{"command":"sh","args":["-c","out=$(proofstack validate examples/data-checks/fixtures/bad.json 2>&1); code=$?; echo \"$out\"; test $code -ne 0 && echo refused"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"is not a check on rows"},{"subject":"stdout","op":"contains","value":"must be an object of the fields a row holds"},{"subject":"stdout","op":"contains","value":"a step waits one way"},{"subject":"stdout","op":"contains","value":"refused"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=$(proofstack validate examples/data-checks/fixtures/bad.json 2>&1); code=$?; echo "$out"; test $code -ne 0 && echo refused'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"is not a check on rows"'
	ps_expect stdout '' contains '"must be an object of the fields a row holds"'
	ps_expect stdout '' contains '"a step waits one way"'
	ps_expect stdout '' contains '"refused"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A message Proofstack can't shape stays as Hurl wrote it
# plan: {"id":"SC-2","title":"A message Proofstack can't shape stays as Hurl wrote it","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the Hurl back end's failure message tests
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the Hurl back end's failure message tests","cli":{"command":"go","args":["test","-count=1","-run","^TestAssertFailure","-v","./formats/test/hurl"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--- PASS: TestAssertFailure "},{"subject":"stdout","op":"contains","value":"--- PASS: TestAssertFailureFilterError"}]}
step_1() {
	ps_cli 'go' \
		--arg 'test' \
		--arg '-count=1' \
		--arg '-run' \
		--arg '^TestAssertFailure' \
		--arg '-v' \
		--arg './formats/test/hurl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--- PASS: TestAssertFailure "'
	ps_expect stdout '' contains '"--- PASS: TestAssertFailureFilterError"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

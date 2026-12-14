#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Each scenario starts with an empty jar
# plan: {"id":"SC-2","title":"Each scenario starts with an empty jar","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the curl back end's cookie test
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the curl back end's cookie test","cli":{"command":"go","args":["test","-count=1","-run","^TestRunCookies$","-v","./formats/test/curl"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--- PASS: TestRunCookies"}]}
step_1() {
	ps_cli 'go' \
		--arg 'test' \
		--arg '-count=1' \
		--arg '-run' \
		--arg '^TestRunCookies$' \
		--arg '-v' \
		--arg './formats/test/curl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--- PASS: TestRunCookies"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

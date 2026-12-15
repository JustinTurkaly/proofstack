#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A data step that would write doesn't validate
# plan: {"id":"SC-2","title":"A data step that would write doesn't validate","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Validate a plan whose data step deletes a key
# plan: {"id":"SC-2.1","kind":"cli","name":"Validate a plan whose data step deletes a key","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","out=$(proofstack validate examples/data-steps/fixtures/writes.json 2>&1); code=$?; echo \"$out\"; test $code -ne 0 && echo refused"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"DEL\" is not a read a data step sends"},{"subject":"stdout","op":"contains","value":"refused"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=$(proofstack validate examples/data-steps/fixtures/writes.json 2>&1); code=$?; echo "$out"; test $code -ne 0 && echo refused'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"DEL\" is not a read a data step sends"'
	ps_expect stdout '' contains '"refused"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

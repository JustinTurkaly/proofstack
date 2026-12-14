#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The conformance suite confirms the cli claims
# plan: {"id":"SC-3","title":"The conformance suite confirms the cli claims","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run the conformance suite for curl and list the cli claims
# plan: {"id":"SC-3.1","kind":"cli","name":"Run the conformance suite for curl and list the cli claims","cli":{"command":"sh","args":["-c","proofstack --json conformance --format curl | jq -c '{passed, cli: [.confirmed[] | select(test(\"cli|exit_code|stdout|stderr\"))]}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.passed","op":"equals","value":true},{"subject":"json","path":"$.cli","op":"equals","value":["capture exit_code","capture stderr","capture stdout","kind cli","subject exit_code","subject stderr","subject stdout"]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json conformance --format curl | jq -c '\''{passed, cli: [.confirmed[] | select(test("cli|exit_code|stdout|stderr"))]}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.passed' equals 'true'
	ps_expect json '.cli' equals '["capture exit_code","capture stderr","capture stdout","kind cli","subject exit_code","subject stderr","subject stdout"]'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

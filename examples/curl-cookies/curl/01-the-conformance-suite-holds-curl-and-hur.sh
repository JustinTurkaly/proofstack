#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The conformance suite holds curl and Hurl to cookies
# plan: {"id":"SC-1","title":"The conformance suite holds curl and Hurl to cookies","covers":["REQ-1","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the conformance suite for curl
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the conformance suite for curl","cli":{"command":"sh","args":["-c","proofstack --json conformance --format curl | jq -c '{passed, cookie: [.scenarios[] | select(.id == \"KS-16\") | .status]}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.passed","op":"equals","value":true},{"subject":"json","path":"$.cookie","op":"equals","value":["passed"]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json conformance --format curl | jq -c '\''{passed, cookie: [.scenarios[] | select(.id == "KS-16") | .status]}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.passed' equals 'true'
	ps_expect json '.cookie' equals '["passed"]'
}

# step: SC-1.2 Run the conformance suite for Hurl
# plan: {"id":"SC-1.2","kind":"cli","name":"Run the conformance suite for Hurl","cli":{"command":"sh","args":["-c","proofstack --json conformance --format hurl | jq -c '{passed, cookie: [.scenarios[] | select(.id == \"KS-16\") | .status]}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.passed","op":"equals","value":true},{"subject":"json","path":"$.cookie","op":"equals","value":["passed"]}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json conformance --format hurl | jq -c '\''{passed, cookie: [.scenarios[] | select(.id == "KS-16") | .status]}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.passed' equals 'true'
	ps_expect json '.cookie' equals '["passed"]'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

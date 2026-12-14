#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: N-1 Say hello
# plan: {"id":"N-1","title":"Say hello","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: N-1.1 Say hello
# plan: {"id":"N-1.1","kind":"cli","name":"Say hello","cli":{"command":"sh","args":["-c","echo hello"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"hello"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'echo hello'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"hello"'
}

ps_run step_1 'N-1.1' 0 0 || exit 1

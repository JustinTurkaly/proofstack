#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Print a token
# plan: {"id":"SC-1","title":"Print a token","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Print the token
# plan: {"id":"SC-1.1","kind":"cli","name":"Print the token","cli":{"command":"sh","args":["-c","echo \"token is $TOKEN\"; echo warn >&2"],"env":[{"name":"TOKEN","value":"{{fixture_token}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"token is"},{"subject":"stderr","op":"contains","value":"warn"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'echo "token is $TOKEN"; echo warn >&2' \
		--env 'TOKEN={{fixture_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"token is"'
	ps_expect stderr '' contains '"warn"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

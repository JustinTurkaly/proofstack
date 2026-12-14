#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Exec stops when the stack isn't up
# plan: {"id":"SC-5","title":"Exec stops when the stack isn't up","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Take the instance down
# plan: {"id":"SC-5.1","kind":"cli","name":"Take the instance down","cli":{"command":"envstack","args":["--json","down","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_1() {
	ps_cli 'envstack' \
		--arg '--json' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-5.2 Run a command through exec
# plan: {"id":"SC-5.2","kind":"cli","name":"Run a command through exec","cli":{"command":"envstack","args":["--json","exec","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec","--","true"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack up"}]}
step_2() {
	ps_cli 'envstack' \
		--arg '--json' \
		--arg 'exec' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec' \
		--arg '--' \
		--arg 'true'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.error.fix' contains '"envstack up"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

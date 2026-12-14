#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: U-1 Leave a mark
# plan: {"id":"U-1","title":"Leave a mark","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: U-1.1 Leave a mark
# plan: {"id":"U-1.1","kind":"cli","name":"Leave a mark","cli":{"command":"sh","args":["-c","touch /tmp/envstack-ensure-ran"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'touch /tmp/envstack-ensure-ran'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'U-1.1' 0 0 || exit 1

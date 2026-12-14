#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: N-1 Seed, then leave a mark
# plan: {"id":"N-1","title":"Seed, then leave a mark","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: N-1.1 Leave a mark
# plan: {"id":"N-1.1","kind":"cli","name":"Leave a mark","cli":{"command":"sh","args":["-c","touch /tmp/envstack-seed-ran"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'touch /tmp/envstack-seed-ran'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: N-1.2 Make a note
# plan: {"id":"N-1.2","kind":"seed","name":"Make a note","seed":{"factory":"note"}}
step_2() {
	echo "a seed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'N-1.1' 0 0 || exit 1
ps_run step_2 'N-1.2' 0 0 || exit 1

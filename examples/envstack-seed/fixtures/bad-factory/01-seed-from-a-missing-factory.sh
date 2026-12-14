#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: B-1 Seed from a missing factory
# plan: {"id":"B-1","title":"Seed from a missing factory","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: B-1.1 Make a widget
# plan: {"id":"B-1.1","kind":"seed","name":"Make a widget","seed":{"factory":"widget","set":[{"name":"title","value":"never made"}]}}
step_1() {
	echo "a seed step runs only under proofstack run" >&2
	return 1
}

# step: B-1.2 Leave a mark
# plan: {"id":"B-1.2","kind":"cli","name":"Leave a mark","cli":{"command":"sh","args":["-c","touch /tmp/envstack-seed-ran"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'touch /tmp/envstack-seed-ran'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'B-1.1' 0 0 || exit 1
ps_run step_2 'B-1.2' 0 0 || exit 1

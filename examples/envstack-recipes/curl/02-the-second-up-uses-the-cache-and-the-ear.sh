#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The second up uses the cache and the earlier build
# plan: {"id":"SC-2","title":"The second up uses the cache and the earlier build","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Bring the stack up again with the same cache
# plan: {"id":"SC-2.1","kind":"cli","name":"Bring the stack up again with the same cache","cli":{"command":"bash","args":["-c","set -o pipefail; ENVSTACK_CACHE=/tmp/envstack-recipes-cache envstack up --json --driver native --file examples/envstack-recipes/stack/envstack.yaml 2>/tmp/envstack-recipes-up2.log | jq -c 'if .driver.tools then [.healthy, [.driver.tools[] | select(.tool == \"wiremock\") | .source]] else . end'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"[true,[\"cache\"]]\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; ENVSTACK_CACHE=/tmp/envstack-recipes-cache envstack up --json --driver native --file examples/envstack-recipes/stack/envstack.yaml 2>/tmp/envstack-recipes-up2.log | jq -c '\''if .driver.tools then [.healthy, [.driver.tools[] | select(.tool == "wiremock") | .source]] else . end'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"[true,[\"cache\"]]\n"'
}

# step: SC-2.2 Read what the second up said about the build
# plan: {"id":"SC-2.2","kind":"cli","name":"Read what the second up said about the build","cli":{"command":"bash","args":["-c","cat /tmp/envstack-recipes-up2.log"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"reused the build of notes: its source hasn't changed"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'cat /tmp/envstack-recipes-up2.log'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"reused the build of notes: its source hasn'\''t changed"'
}

# step: SC-2.3 Take the stack down
# plan: {"id":"SC-2.3","kind":"cli","name":"Take the stack down","cli":{"command":"bash","args":["-c","envstack down --file examples/envstack-recipes/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-recipes/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

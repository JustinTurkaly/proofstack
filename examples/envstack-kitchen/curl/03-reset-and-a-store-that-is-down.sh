#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Reset, and a store that is down
# plan: {"id":"SC-3","title":"Reset, and a store that is down","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Reset the stack
# plan: {"id":"SC-3.1","kind":"cli","name":"Reset the stack","cli":{"command":"envstack","args":["reset","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.reset.action","op":"equals","value":"restored"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'reset' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.reset.action' equals '"restored"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
}

# step: SC-3.2 Read a store that is down
# plan: {"id":"SC-3.2","kind":"cli","name":"Read a store that is down","cli":{"command":"sh","args":["-c","docker compose -p kitchen-main stop kv >/dev/null 2>&1; envstack data schema kv.test.conf --json --file examples/envstack-kitchen/stack/envstack.yaml; c=$?; docker compose -p kitchen-main start kv >/dev/null 2>&1; exit $c"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.error.message","op":"contains","value":"store kv can't be reached"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack health"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p kitchen-main stop kv >/dev/null 2>&1; envstack data schema kv.test.conf --json --file examples/envstack-kitchen/stack/envstack.yaml; c=$?; docker compose -p kitchen-main start kv >/dev/null 2>&1; exit $c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.error.message' contains '"store kv can'\''t be reached"'
	ps_expect json '.error.fix' contains '"envstack health"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

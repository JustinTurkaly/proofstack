#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A port that is already in use
# plan: {"id":"SC-3","title":"A port that is already in use","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Start the fixed-port stack as instance first
# plan: {"id":"SC-3.1","kind":"cli","name":"Start the fixed-port stack as instance first","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/fixed.yaml","--instance","first"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/fixed.yaml' \
		--arg '--instance' \
		--arg 'first'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-3.2 Start it again as instance second, on the same port
# plan: {"id":"SC-3.2","kind":"cli","name":"Start it again as instance second, on the same port","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/fixed.yaml","--instance","second"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.services[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.services[0].check","op":"equals","value":"port 18431 is free"},{"subject":"json","path":"$.services[0].expected","op":"equals","value":"free"},{"subject":"json","path":"$.services[0].actual","op":"equals","value":"in use by another process"},{"subject":"json","path":"$.services[0].fix","op":"contains","value":"lsof -i :18431"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/fixed.yaml' \
		--arg '--instance' \
		--arg 'second'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.services[0].state' equals '"failed"'
	ps_expect json '.services[0].check' equals '"port 18431 is free"'
	ps_expect json '.services[0].expected' equals '"free"'
	ps_expect json '.services[0].actual' equals '"in use by another process"'
	ps_expect json '.services[0].fix' contains '"lsof -i :18431"'
}

# step: SC-3.3 Stop instance second
# plan: {"id":"SC-3.3","kind":"cli","name":"Stop instance second","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/fixed.yaml","--instance","second"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/fixed.yaml' \
		--arg '--instance' \
		--arg 'second'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-3.4 Stop instance first
# plan: {"id":"SC-3.4","kind":"cli","name":"Stop instance first","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/fixed.yaml","--instance","first"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/fixed.yaml' \
		--arg '--instance' \
		--arg 'first'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1
ps_run step_4 'SC-3.4' 0 0 || exit 1

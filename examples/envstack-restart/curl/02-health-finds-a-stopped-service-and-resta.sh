#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Health finds a stopped service and restart brings it back
# plan: {"id":"SC-2","title":"Health finds a stopped service and restart brings it back","covers":["REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Stop the worker behind Envstack's back
# plan: {"id":"SC-2.1","kind":"cli","name":"Stop the worker behind Envstack's back","cli":{"command":"sh","args":["-c","kill \"$(jq -r '.services[] | select(.name == \"worker\") | .pid' examples/envstack-health/stack/.envstack/again/state.json)\""]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'kill "$(jq -r '\''.services[] | select(.name == "worker") | .pid'\'' examples/envstack-health/stack/.envstack/again/state.json)"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-2.2 Check the stack with health
# plan: {"id":"SC-2.2","kind":"cli","name":"Check the stack with health","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"worker"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"failed"},{"subject":"json","path":"$.services[1].log_tail","op":"contains","value":"worker up"},{"subject":"json","path":"$.services[1].fix","op":"contains","value":"envstack restart worker"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"not_checked"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[1].name' equals '"worker"'
	ps_expect json '.services[1].state' equals '"failed"'
	ps_expect json '.services[1].log_tail' contains '"worker up"'
	ps_expect json '.services[1].fix' contains '"envstack restart worker"'
	ps_expect json '.surfaces[0].state' equals '"not_checked"'
}

# step: SC-2.3 Restart the worker
# plan: {"id":"SC-2.3","kind":"cli","name":"Restart the worker","cli":{"command":"envstack","args":["restart","worker","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.restarted","op":"equals","value":"worker"},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'restart' \
		--arg 'worker' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.restarted' equals '"worker"'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.services[1].state' equals '"healthy"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
}

# step: SC-2.4 Restart api, which is rebuilt and keeps its port
# plan: {"id":"SC-2.4","kind":"cli","name":"Restart api, which is rebuilt and keeps its port","cli":{"command":"envstack","args":["restart","api","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.restarted","op":"equals","value":"api"},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].ready_ms","op":"at_least","value":900}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'restart' \
		--arg 'api' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.restarted' equals '"api"'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[0].ready_ms' at_least '900'
}

# step: SC-2.5 Stop instance again
# plan: {"id":"SC-2.5","kind":"cli","name":"Stop instance again","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1

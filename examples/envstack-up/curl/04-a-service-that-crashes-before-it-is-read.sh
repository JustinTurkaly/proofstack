#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A service that crashes before it is ready
# plan: {"id":"SC-4","title":"A service that crashes before it is ready","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Start a stack whose broken service exits 3
# plan: {"id":"SC-4.1","kind":"cli","name":"Start a stack whose broken service exits 3","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-up/fixtures/crash/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.services[0].name","op":"equals","value":"broken"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.services[0].exit_code","op":"equals","value":3},{"subject":"json","path":"$.services[0].check","op":"ends_with","value":"/healthz"},{"subject":"json","path":"$.services[0].log_tail","op":"contains","value":"cannot read config/local.yaml"},{"subject":"json","path":"$.services[0].fix","op":"exists"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"web"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"not_started"},{"subject":"json","path":"$.services[1].blocked_by","op":"equals","value":"broken"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/fixtures/crash/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.services[0].name' equals '"broken"'
	ps_expect json '.services[0].state' equals '"failed"'
	ps_expect json '.services[0].exit_code' equals '3'
	ps_expect json '.services[0].check' ends_with '"/healthz"'
	ps_expect json '.services[0].log_tail' contains '"cannot read config/local.yaml"'
	ps_expect json '.services[0].fix' exists
	ps_expect json '.services[1].name' equals '"web"'
	ps_expect json '.services[1].state' equals '"not_started"'
	ps_expect json '.services[1].blocked_by' equals '"broken"'
}

# step: SC-4.2 Stop the crash stack
# plan: {"id":"SC-4.2","kind":"cli","name":"Stop the crash stack","cli":{"command":"envstack","args":["down","--file","examples/envstack-up/fixtures/crash/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-up/fixtures/crash/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

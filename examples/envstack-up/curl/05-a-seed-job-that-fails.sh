#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 A seed job that fails
# plan: {"id":"SC-5","title":"A seed job that fails","covers":["REQ-3","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Start a stack whose seed job exits 4
# plan: {"id":"SC-5.1","kind":"cli","name":"Start a stack whose seed job exits 4","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-up/fixtures/bad-seed/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"seed"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.dependencies[0].exit_code","op":"equals","value":4},{"subject":"json","path":"$.dependencies[0].log_tail","op":"contains","value":"no route to the database"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"app"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"not_started"},{"subject":"json","path":"$.services[0].blocked_by","op":"equals","value":"seed"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/fixtures/bad-seed/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.dependencies[0].name' equals '"seed"'
	ps_expect json '.dependencies[0].state' equals '"failed"'
	ps_expect json '.dependencies[0].exit_code' equals '4'
	ps_expect json '.dependencies[0].log_tail' contains '"no route to the database"'
	ps_expect json '.services[0].name' equals '"app"'
	ps_expect json '.services[0].state' equals '"not_started"'
	ps_expect json '.services[0].blocked_by' equals '"seed"'
}

# step: SC-5.2 Stop the bad-seed stack
# plan: {"id":"SC-5.2","kind":"cli","name":"Stop the bad-seed stack","cli":{"command":"envstack","args":["down","--file","examples/envstack-up/fixtures/bad-seed/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-up/fixtures/bad-seed/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 One of every store, up and healthy
# plan: {"id":"SC-1","title":"One of every store, up and healthy","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the kitchen-sink stack
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the kitchen-sink stack","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies","op":"count","value":5},{"subject":"json","path":"$.services","op":"count","value":2},{"subject":"json","path":"$.surfaces[0].name","op":"equals","value":"shop"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies' count '5'
	ps_expect json '.services' count '2'
	ps_expect json '.surfaces[0].name' equals '"shop"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
}

# step: SC-1.2 List the stores
# plan: {"id":"SC-1.2","kind":"cli","name":"List the stores","cli":{"command":"envstack","args":["data","stores","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"kind\": \"postgres\""},{"subject":"stdout","op":"contains","value":"\"kind\": \"redis\""},{"subject":"stdout","op":"contains","value":"\"kind\": \"pulsar\""},{"subject":"stdout","op":"contains","value":"\"kind\": \"aerospike\""},{"subject":"stdout","op":"contains","value":"\"kind\": \"wiremock\""},{"subject":"stdout","op":"contains","value":"\"kind\": \"http\""},{"subject":"stdout","op":"contains","value":"\"name\": \"bus.orders\""},{"subject":"stdout","op":"contains","value":"\"name\": \"kv.test.orders\""}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'stores' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"kind\": \"postgres\""'
	ps_expect stdout '' contains '"\"kind\": \"redis\""'
	ps_expect stdout '' contains '"\"kind\": \"pulsar\""'
	ps_expect stdout '' contains '"\"kind\": \"aerospike\""'
	ps_expect stdout '' contains '"\"kind\": \"wiremock\""'
	ps_expect stdout '' contains '"\"kind\": \"http\""'
	ps_expect stdout '' contains '"\"name\": \"bus.orders\""'
	ps_expect stdout '' contains '"\"name\": \"kv.test.orders\""'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

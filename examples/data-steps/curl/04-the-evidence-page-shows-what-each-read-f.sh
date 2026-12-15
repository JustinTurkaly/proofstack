#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page shows what each read found
# plan: {"id":"SC-4","title":"The evidence page shows what each read found","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Open the evidence page for the order run
# plan: {"id":"SC-4.1","kind":"cli","name":"Open the evidence page for the order run","covers":["REQ-7"],"cli":{"command":"sh","args":["-c","grep -o -e 'Redis read' -e 'Aerospike read' -e 'Pulsar read' -e 'WireMock read' -e 'GET order:209' -e 'No records matched' out/evidence-data-steps-orders.html | sort | uniq -c"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"Redis read"},{"subject":"stdout","op":"contains","value":"Aerospike read"},{"subject":"stdout","op":"contains","value":"Pulsar read"},{"subject":"stdout","op":"contains","value":"WireMock read"},{"subject":"stdout","op":"contains","value":"GET order:209"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -o -e '\''Redis read'\'' -e '\''Aerospike read'\'' -e '\''Pulsar read'\'' -e '\''WireMock read'\'' -e '\''GET order:209'\'' -e '\''No records matched'\'' out/evidence-data-steps-orders.html | sort | uniq -c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"Redis read"'
	ps_expect stdout '' contains '"Aerospike read"'
	ps_expect stdout '' contains '"Pulsar read"'
	ps_expect stdout '' contains '"WireMock read"'
	ps_expect stdout '' contains '"GET order:209"'
}

# step: SC-4.2 Take the stack down
# plan: {"id":"SC-4.2","kind":"cli","name":"Take the stack down","covers":["REQ-7"],"cli":{"command":"sh","args":["-c","envstack down --file examples/envstack-kitchen/stack/envstack.yaml --instance datasteps"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-kitchen/stack/envstack.yaml --instance datasteps'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

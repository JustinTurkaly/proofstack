#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Read a step's code from the command line
# plan: {"id":"SC-2","title":"Read a step's code from the command line","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Read the order step's code as JSON
# plan: {"id":"SC-2.1","kind":"cli","name":"Read the order step's code as JSON","cli":{"command":"proofstack","args":["--json","replay","show","/tmp/replay-demo","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.service","op":"equals","value":"demo"},{"subject":"json","path":"$.step","op":"equals","value":"SC-1.1"},{"subject":"json","path":"$.request.method","op":"equals","value":"POST"},{"subject":"json","path":"$.request.path","op":"equals","value":"/orders"},{"subject":"json","path":"$.total_stops","op":"greater_than","value":10},{"subject":"stdout","op":"contains","value":"main.price.func1"},{"subject":"stdout","op":"contains","value":"examples/replaydemo/main.go"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'replay' \
		--arg 'show' \
		--arg '/tmp/replay-demo' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.service' equals '"demo"'
	ps_expect json '.step' equals '"SC-1.1"'
	ps_expect json '.request.method' equals '"POST"'
	ps_expect json '.request.path' equals '"/orders"'
	ps_expect json '.total_stops' greater_than '10'
	ps_expect stdout '' contains '"main.price.func1"'
	ps_expect stdout '' contains '"examples/replaydemo/main.go"'
}

# step: SC-2.2 Read the rejected order's code as text
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the rejected order's code as text","cli":{"command":"proofstack","args":["replay","show","--limit","14","/tmp/replay-demo","SC-1.3"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"main.orderIn.validate"},{"subject":"stdout","op":"contains","value":"kale"}]}
step_2() {
	ps_cli 'proofstack' \
		--arg 'replay' \
		--arg 'show' \
		--arg '--limit' \
		--arg '14' \
		--arg '/tmp/replay-demo' \
		--arg 'SC-1.3'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"main.orderIn.validate"'
	ps_expect stdout '' contains '"kale"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Read each hop from the command line
# plan: {"id":"SC-3","title":"Read each hop from the command line","covers":["REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 List the order step's hops
# plan: {"id":"SC-3.1","kind":"cli","name":"List the order step's hops","cli":{"command":"proofstack","args":["replay","show","--limit","3","/tmp/chain-run","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"> 1. orders: POST /orders"},{"subject":"stdout","op":"contains","value":"2. kitchen: message on persistent://public/default/tea-orders"},{"subject":"stdout","op":"contains","value":"--hop N"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'replay' \
		--arg 'show' \
		--arg '--limit' \
		--arg '3' \
		--arg '/tmp/chain-run' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"> 1. orders: POST /orders"'
	ps_expect stdout '' contains '"2. kitchen: message on persistent://public/default/tea-orders"'
	ps_expect stdout '' contains '"--hop N"'
}

# step: SC-3.2 Read hop 2 as JSON
# plan: {"id":"SC-3.2","kind":"cli","name":"Read hop 2 as JSON","cli":{"command":"proofstack","args":["--json","replay","show","--hop","2","/tmp/chain-run","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.service","op":"equals","value":"kitchen"},{"subject":"json","path":"$.hop","op":"equals","value":2},{"subject":"json","path":"$.request.kind","op":"equals","value":"message"}]}
step_2() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'replay' \
		--arg 'show' \
		--arg '--hop' \
		--arg '2' \
		--arg '/tmp/chain-run' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.service' equals '"kitchen"'
	ps_expect json '.hop' equals '2'
	ps_expect json '.request.kind' equals '"message"'
}

# step: SC-3.3 Read hop 2 as text
# plan: {"id":"SC-3.3","kind":"cli","name":"Read hop 2 as text","cli":{"command":"proofstack","args":["replay","show","--hop","2","/tmp/chain-run","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"main.(*kitchen).handle"},{"subject":"stdout","op":"contains","value":"main.steepSeconds"}]}
step_3() {
	ps_cli 'proofstack' \
		--arg 'replay' \
		--arg 'show' \
		--arg '--hop' \
		--arg '2' \
		--arg '/tmp/chain-run' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"main.(*kitchen).handle"'
	ps_expect stdout '' contains '"main.steepSeconds"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

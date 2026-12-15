#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Record an order through the kitchen
# plan: {"id":"SC-1","title":"Record an order through the kitchen","covers":["REQ-1","REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the tea shop plan with replay on both services
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the tea shop plan with replay on both services","cli":{"command":"sh","args":["-c","rm -rf /tmp/chain-run && cp -r examples/replay/chain/demo/curl /tmp/chain-run && proofstack --json run --replay orders={{orders_dlv}} --replay kitchen={{kitchen_dlv}} --replay-module github.com/JustinTurkaly/proofstack/examples/chaindemo --replay-entry 'kitchen=\\.handle$' --commit \"$(git rev-parse HEAD)\" --html /tmp/chain-run/evidence.html /tmp/chain-run"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"duration","op":"less_than","value":90000}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/chain-run && cp -r examples/replay/chain/demo/curl /tmp/chain-run && proofstack --json run --replay orders={{orders_dlv}} --replay kitchen={{kitchen_dlv}} --replay-module github.com/JustinTurkaly/proofstack/examples/chaindemo --replay-entry '\''kitchen=\.handle$'\'' --commit "$(git rev-parse HEAD)" --html /tmp/chain-run/evidence.html /tmp/chain-run'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect duration '' less_than '90000'
}

# step: SC-1.2 Validate the run and both recordings
# plan: {"id":"SC-1.2","kind":"cli","name":"Validate the run and both recordings","cli":{"command":"proofstack","args":["--json","validate","/tmp/chain-run/.proofstack/run.json","/tmp/chain-run/.proofstack/replay/orders.json","/tmp/chain-run/.proofstack/replay/kitchen.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'validate' \
		--arg '/tmp/chain-run/.proofstack/run.json' \
		--arg '/tmp/chain-run/.proofstack/replay/orders.json' \
		--arg '/tmp/chain-run/.proofstack/replay/kitchen.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-1.3 Read the order step's chain
# plan: {"id":"SC-1.3","kind":"cli","name":"Read the order step's chain","cli":{"command":"sh","args":["-c","jq -c '[.scenarios[].steps[] | select(.id == \"SC-1.1\") | .replay][0] | {two_or_more: ((.chain | length) >= 2), first: (.chain[0].service + \" \" + .chain[0].kind + \" \" + .chain[0].label), second: (.chain[1].service + \" \" + .chain[1].kind), trace: ((.trace_id // \"\") | test(\"^[0-9a-f]{32}$\"))}' /tmp/chain-run/.proofstack/run.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.two_or_more","op":"equals","value":true},{"subject":"json","path":"$.first","op":"equals","value":"orders http POST /orders"},{"subject":"json","path":"$.second","op":"equals","value":"kitchen message"},{"subject":"json","path":"$.trace","op":"equals","value":true}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -c '\''[.scenarios[].steps[] | select(.id == "SC-1.1") | .replay][0] | {two_or_more: ((.chain | length) >= 2), first: (.chain[0].service + " " + .chain[0].kind + " " + .chain[0].label), second: (.chain[1].service + " " + .chain[1].kind), trace: ((.trace_id // "") | test("^[0-9a-f]{32}$"))}'\'' /tmp/chain-run/.proofstack/run.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.two_or_more' equals 'true'
	ps_expect json '.first' equals '"orders http POST /orders"'
	ps_expect json '.second' equals '"kitchen message"'
	ps_expect json '.trace' equals 'true'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 An order placed through the API is in every store
# plan: {"id":"SC-1","title":"An order placed through the API is in every store","covers":["REQ-1","REQ-2","REQ-3","REQ-5","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Place order 209 and read it back from every store
# plan: {"id":"SC-1.1","kind":"cli","name":"Place order 209 and read it back from every store","covers":["REQ-1","REQ-3","REQ-5"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/data-steps-orders && cp -r examples/data-steps/fixtures/orders /tmp/data-steps-orders && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datasteps -o /tmp/data-steps-orders.json --html out/evidence-data-steps-orders.html /tmp/data-steps-orders >&2; jq '{status, s: (.scenarios[0].steps | map({key: (.id | sub(\"D-1.\"; \"s\")), value: .}) | from_entries)}' /tmp/data-steps-orders.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s2.query.store","op":"equals","value":"redis"},{"subject":"json","path":"$.s.s2.query.connection","op":"equals","value":"cache_url"},{"subject":"json","path":"$.s.s2.query.text","op":"equals","value":"GET order:209"},{"subject":"json","path":"$.s.s2.query.row_count","op":"equals","value":1},{"subject":"json","path":"$.s.s3.query.text","op":"equals","value":"SCAN order:2* where key = order:209"},{"subject":"json","path":"$.s.s3.query.row_count","op":"equals","value":1},{"subject":"json","path":"$.s.s4.query.store","op":"equals","value":"aerospike"},{"subject":"json","path":"$.s.s4.captures[0].value","op":"equals","value":"lamp"},{"subject":"json","path":"$.s.s5.query.text","op":"equals","value":"scan test.orders where item = lamp"},{"subject":"json","path":"$.s.s6.query.store","op":"equals","value":"pulsar"},{"subject":"json","path":"$.s.s6.query.text","op":"contains","value":"persistent://public/default/orders"},{"subject":"json","path":"$.s.s6.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s7.query.store","op":"equals","value":"wiremock"},{"subject":"json","path":"$.s.s7.status","op":"equals","value":"passed"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/data-steps-orders && cp -r examples/data-steps/fixtures/orders /tmp/data-steps-orders && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datasteps -o /tmp/data-steps-orders.json --html out/evidence-data-steps-orders.html /tmp/data-steps-orders >&2; jq '\''{status, s: (.scenarios[0].steps | map({key: (.id | sub("D-1."; "s")), value: .}) | from_entries)}'\'' /tmp/data-steps-orders.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.s.s2.query.store' equals '"redis"'
	ps_expect json '.s.s2.query.connection' equals '"cache_url"'
	ps_expect json '.s.s2.query.text' equals '"GET order:209"'
	ps_expect json '.s.s2.query.row_count' equals '1'
	ps_expect json '.s.s3.query.text' equals '"SCAN order:2* where key = order:209"'
	ps_expect json '.s.s3.query.row_count' equals '1'
	ps_expect json '.s.s4.query.store' equals '"aerospike"'
	ps_expect json '.s.s4.captures[0].value' equals '"lamp"'
	ps_expect json '.s.s5.query.text' equals '"scan test.orders where item = lamp"'
	ps_expect json '.s.s6.query.store' equals '"pulsar"'
	ps_expect json '.s.s6.query.text' contains '"persistent://public/default/orders"'
	ps_expect json '.s.s6.status' equals '"passed"'
	ps_expect json '.s.s7.query.store' equals '"wiremock"'
	ps_expect json '.s.s7.status' equals '"passed"'
}

# step: SC-1.2 The run keeps no store address
# plan: {"id":"SC-1.2","kind":"cli","name":"The run keeps no store address","covers":["REQ-2"],"cli":{"command":"sh","args":["-c","jq -c '[.scenarios[].steps[] | {query, error}]' /tmp/data-steps-orders.json | grep -c -e 'redis[:]//' -e 'aerospike[:]//' -e '127[.]0[.]0[.]1'; test $? -eq 1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"0"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -c '\''[.scenarios[].steps[] | {query, error}]'\'' /tmp/data-steps-orders.json | grep -c -e '\''redis[:]//'\'' -e '\''aerospike[:]//'\'' -e '\''127[.]0[.]0[.]1'\''; test $? -eq 1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"0"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: D-1 Order 209 in every store
# plan: {"id":"D-1","title":"Order 209 in every store","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: D-1.1 Place order 209 for a lamp
# plan: {"id":"D-1.1","kind":"http","name":"Place order 209 for a lamp","request":{"method":"POST","url":"{{writer_url}}/orders?id=209&item=lamp"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.written","op":"equals","value":true}]}
step_1() {
	ps_request 'POST' '{{writer_url}}/orders?id=209&item=lamp'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.written' equals 'true'
}

# step: D-1.2 Redis holds the order under its key
# plan: {"id":"D-1.2","kind":"data","name":"Redis holds the order under its key","data":{"store":"redis","connection":"cache_url","command":["GET","order:209"]},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"value","op":"equals","value":"lamp"}]}
step_2() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: D-1.3 A Redis scan finds the order's key
# plan: {"id":"D-1.3","kind":"data","name":"A Redis scan finds the order's key","data":{"store":"redis","connection":"cache_url","command":["SCAN","order:2*"],"where":[{"name":"key","value":"order:209"}]},"expect":[{"subject":"row_count","op":"equals","value":1}]}
step_3() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: D-1.4 Aerospike holds the order under key 209
# plan: {"id":"D-1.4","kind":"data","name":"Aerospike holds the order under key 209","data":{"store":"aerospike","connection":"kv_url","namespace":"test","set":"orders","key":"209"},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"item","op":"equals","value":"lamp"}],"capture":[{"name":"aero_item","subject":"row","row":0,"column":"item"}]}
step_4() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: D-1.5 An Aerospike scan finds a lamp order
# plan: {"id":"D-1.5","kind":"data","name":"An Aerospike scan finds a lamp order","data":{"store":"aerospike","connection":"kv_url","namespace":"test","set":"orders","where":[{"name":"item","value":"{{aero_item}}"}]},"expect":[{"subject":"row_count","op":"at_least","value":1}]}
step_5() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: D-1.6 The orders topic has a message keyed 209
# plan: {"id":"D-1.6","kind":"data","name":"The orders topic has a message keyed 209","data":{"store":"pulsar","connection":"bus_admin","topic":"orders","where":[{"name":"key","value":"209"}]},"expect":[{"subject":"row_count","op":"at_least","value":1},{"subject":"row","row":0,"column":"value","op":"equals","value":"lamp"}],"retry":{"count":5,"interval_ms":1000}}
step_6() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

# step: D-1.7 WireMock saw the writer ask for a rate
# plan: {"id":"D-1.7","kind":"data","name":"WireMock saw the writer ask for a rate","data":{"store":"wiremock","connection":"rates_url","method":"GET","path":"/rate"},"expect":[{"subject":"row_count","op":"at_least","value":1},{"subject":"row","row":0,"column":"path","op":"equals","value":"/rate"}]}
step_7() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'D-1.1' 0 0 || exit 1
ps_run step_2 'D-1.2' 0 0 || exit 1
ps_run step_3 'D-1.3' 0 0 || exit 1
ps_run step_4 'D-1.4' 0 0 || exit 1
ps_run step_5 'D-1.5' 0 0 || exit 1
ps_run step_6 'D-1.6' 0 0 || exit 1
ps_run step_7 'D-1.7' 0 0 || exit 1

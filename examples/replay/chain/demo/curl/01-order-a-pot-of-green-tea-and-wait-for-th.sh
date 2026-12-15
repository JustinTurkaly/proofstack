#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Order a pot of green tea and wait for the kitchen
# plan: {"id":"SC-1","title":"Order a pot of green tea and wait for the kitchen","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Order three cups of green tea
# plan: {"id":"SC-1.1","kind":"http","name":"Order three cups of green tea","request":{"method":"POST","url":"{{base_url}}/orders","headers":[{"name":"Content-Type","value":"application/json"}],"body":{"json":{"item":"green tea","qty":3}}},"expect":[{"subject":"status","op":"equals","value":202},{"subject":"json","path":"$.status","op":"equals","value":"brewing"}],"capture":[{"name":"order_id","subject":"json","path":"$.id"}]}
step_1() {
	ps_request 'POST' '{{base_url}}/orders' \
		--header 'Content-Type: application/json' \
		--json '{"item":"green tea","qty":3}'
	ps_capture 'order_id' json '.id'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '202'
	ps_expect json '.status' equals '"brewing"'
}

# step: SC-1.2 Wait until the kitchen says it's ready
# plan: {"id":"SC-1.2","kind":"http","name":"Wait until the kitchen says it's ready","request":{"method":"GET","url":"{{base_url}}/orders/{{order_id}}"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.status","op":"equals","value":"ready"},{"subject":"json","path":"$.steep_seconds","op":"equals","value":150}],"retry":{"count":40,"interval_ms":500}}
step_2() {
	ps_request 'GET' '{{base_url}}/orders/{{order_id}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.status' equals '"ready"'
	ps_expect json '.steep_seconds' equals '150'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 40 500 || exit 1

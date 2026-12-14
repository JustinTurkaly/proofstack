#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Order tea with a coupon
# plan: {"id":"SC-1","title":"Order tea with a coupon","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Place an order with the TENOFF coupon
# plan: {"id":"SC-1.1","kind":"http","name":"Place an order with the TENOFF coupon","request":{"method":"POST","url":"{{base_url}}/orders","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"item":"tea","qty":3,"coupon":"TENOFF"}}},"expect":[{"subject":"status","op":"equals","value":201},{"subject":"json","path":"$.total_cents","op":"equals","value":1215}],"capture":[{"name":"order_id","subject":"json","path":"$.id"}]}
step_1() {
	ps_request 'POST' '{{base_url}}/orders' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"item":"tea","qty":3,"coupon":"TENOFF"}'
	ps_capture 'order_id' json '.id'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
	ps_expect json '.total_cents' equals '1215'
}

# step: SC-1.2 Read the order back
# plan: {"id":"SC-1.2","kind":"http","name":"Read the order back","request":{"method":"GET","url":"{{base_url}}/orders/{{order_id}}","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"}]},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.item","op":"equals","value":"tea"}]}
step_2() {
	ps_request 'GET' '{{base_url}}/orders/{{order_id}}' \
		--header 'Authorization: Bearer {{api_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.item' equals '"tea"'
}

# step: SC-1.3 Order an item the shop doesn't sell
# plan: {"id":"SC-1.3","kind":"http","name":"Order an item the shop doesn't sell","request":{"method":"POST","url":"{{base_url}}/orders","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"},{"name":"Content-Type","value":"application/json"}],"body":{"json":{"item":"kale","qty":1}}},"expect":[{"subject":"status","op":"equals","value":422}]}
step_3() {
	ps_request 'POST' '{{base_url}}/orders' \
		--header 'Authorization: Bearer {{api_token}}' \
		--header 'Content-Type: application/json' \
		--json '{"item":"kale","qty":1}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '422'
}

# step: SC-1.4 Check the service is healthy
# plan: {"id":"SC-1.4","kind":"http","name":"Check the service is healthy","request":{"method":"GET","url":"{{base_url}}/healthz"},"expect":[{"subject":"status","op":"equals","value":200}]}
step_4() {
	ps_request 'GET' '{{base_url}}/healthz'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
}

# step: SC-1.5 Look up an order by a wrong id that holds the token
# plan: {"id":"SC-1.5","kind":"http","name":"Look up an order by a wrong id that holds the token","request":{"method":"GET","url":"{{base_url}}/orders/{{api_token}}","headers":[{"name":"Authorization","value":"Bearer {{api_token}}"}]},"expect":[{"subject":"status","op":"equals","value":404}]}
step_5() {
	ps_request 'GET' '{{base_url}}/orders/{{api_token}}' \
		--header 'Authorization: Bearer {{api_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '404'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1
ps_run step_5 'SC-1.5' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: C-1 Orders written now and later pass the same checks
# plan: {"id":"C-1","title":"Orders written now and later pass the same checks","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: C-1.1 Place order 210 for a kettle
# plan: {"id":"C-1.1","kind":"http","name":"Place order 210 for a kettle","request":{"method":"POST","url":"{{writer_url}}/orders?id=210&item=kettle"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.written","op":"equals","value":true}]}
step_1() {
	ps_request 'POST' '{{writer_url}}/orders?id=210&item=kettle'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.written' equals 'true'
}

# step: C-1.2 Order 210 is in the orders table
# plan: {"id":"C-1.2","kind":"sql","name":"Order 210 is in the orders table","sql":{"connection":"db_url","query":"select id, item from orders where id in (210, 211) order by id"},"expect":[{"subject":"rows","op":"match","value":{"id":210,"item":"kettle"}},{"subject":"rows","op":"count","value":1,"where":{"id":210}}]}
step_2() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: C-1.3 Place order 211 for a mug, written in 2.5 seconds
# plan: {"id":"C-1.3","kind":"http","name":"Place order 211 for a mug, written in 2.5 seconds","request":{"method":"POST","url":"{{writer_url}}/orders?id=211&item=mug&later_ms=2500"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.queued","op":"equals","value":true}]}
step_3() {
	ps_request 'POST' '{{writer_url}}/orders?id=211&item=mug&later_ms=2500'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.queued' equals 'true'
}

# step: C-1.4 Order 211 lands in the orders table
# plan: {"id":"C-1.4","kind":"sql","name":"Order 211 lands in the orders table","sql":{"connection":"db_url","query":"select id, item from orders where id = 211"},"expect":[{"subject":"rows","op":"match","value":{"id":211,"item":"mug"}}],"eventually":{"timeout_ms":20000,"interval_ms":500}}
step_4() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: C-1.5 The orders topic has order 211 and order 210, and nothing keyed 999
# plan: {"id":"C-1.5","kind":"data","name":"The orders topic has order 211 and order 210, and nothing keyed 999","data":{"store":"pulsar","connection":"bus_admin","topic":"orders"},"expect":[{"subject":"rows","op":"exists","where":{"key":"211"}},{"subject":"rows","op":"absent","where":{"key":"999"}},{"subject":"rows","op":"match","value":{"key":"210","value":"kettle"}}],"eventually":{"timeout_ms":20000,"interval_ms":500}}
step_5() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'C-1.1' 0 0 || exit 1
ps_run step_2 'C-1.2' 0 0 || exit 1
ps_run step_3 'C-1.3' 0 0 || exit 1
ps_run step_4 'C-1.4' 0 0 || exit 1
ps_run step_5 'C-1.5' 0 0 || exit 1

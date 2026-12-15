#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-1 The wrong item
# plan: {"id":"F-1","title":"The wrong item","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-1.1 Place order 212 for a kettle
# plan: {"id":"F-1.1","kind":"http","name":"Place order 212 for a kettle","request":{"method":"POST","url":"{{writer_url}}/orders?id=212&item=kettle"},"expect":[{"subject":"status","op":"equals","value":200}]}
step_1() {
	ps_request 'POST' '{{writer_url}}/orders?id=212&item=kettle'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
}

# step: F-1.2 Order 212 is a teapot
# plan: {"id":"F-1.2","kind":"sql","name":"Order 212 is a teapot","sql":{"connection":"db_url","query":"select id, item from orders where id = 212"},"expect":[{"subject":"rows","op":"match","value":{"id":212,"item":"teapot"}}]}
step_2() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-1.1' 0 0 || exit 1
ps_run step_2 'F-1.2' 0 0 || exit 1

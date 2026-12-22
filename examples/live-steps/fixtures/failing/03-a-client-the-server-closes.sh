#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-3 A client the server closes
# plan: {"id":"F-3","title":"A client the server closes","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-3.1 Dot joins, and nothing after this looks at the connection
# plan: {"id":"F-3.1","kind":"live","name":"Dot joins, and nothing after this looks at the connection","live":{"actions":[{"do":"open","client":"dot","url":"{{base_url}}/ws","query":[{"name":"name","value":"dot"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"dot","payload":{"join":"shed"}}]},"expect":[{"subject":"rows","op":"exists","where":{"client":"dot","payload.type":"welcome"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: F-3.2 Dot is removed
# plan: {"id":"F-3.2","kind":"http","name":"Dot is removed","request":{"method":"DELETE","url":"{{base_url}}/members/dot"},"expect":[{"subject":"status","op":"equals","value":204}]}
step_2() {
	ps_request 'DELETE' '{{base_url}}/members/dot'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '204'
}

# step: F-3.3 A message is posted after Dot is gone
# plan: {"id":"F-3.3","kind":"http","name":"A message is posted after Dot is gone","request":{"method":"POST","url":"{{base_url}}/rooms/shed/messages","body":{"json":{"from":"ana","text":"Dot?"}}},"expect":[{"subject":"status","op":"equals","value":201}]}
step_3() {
	ps_request 'POST' '{{base_url}}/rooms/shed/messages' \
		--header 'Content-Type: application/json' \
		--json '{"from":"ana","text":"Dot?"}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
}

ps_run step_1 'F-3.1' 0 0 || exit 1
ps_run step_2 'F-3.2' 0 0 || exit 1
ps_run step_3 'F-3.3' 0 0 || exit 1

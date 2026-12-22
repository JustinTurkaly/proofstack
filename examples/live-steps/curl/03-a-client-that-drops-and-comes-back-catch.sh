#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A client that drops and comes back catches up
# plan: {"id":"SC-3","title":"A client that drops and comes back catches up","covers":["REQ-1","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Ben joins, then the connection drops
# plan: {"id":"SC-3.1","kind":"live","name":"Ben joins, then the connection drops","live":{"actions":[{"do":"open","client":"ben","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ben","topic":"room:porch"},{"do":"drop","client":"ben"}]},"expect":[{"subject":"rows","op":"in_order","value":[{"event":"joined"},{"event":"dropped"}],"where":{"client":"ben","conn":1}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-3.2 A message is posted while Ben is away
# plan: {"id":"SC-3.2","kind":"http","name":"A message is posted while Ben is away","request":{"method":"POST","url":"{{base_url}}/rooms/porch/messages","body":{"json":{"from":"ana","text":"It is raining"}}},"expect":[{"subject":"status","op":"equals","value":201}]}
step_2() {
	ps_request 'POST' '{{base_url}}/rooms/porch/messages' \
		--header 'Content-Type: application/json' \
		--json '{"from":"ana","text":"It is raining"}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
}

# step: SC-3.3 Ben comes back and the join's answer holds the missed message
# plan: {"id":"SC-3.3","kind":"live","name":"Ben comes back and the join's answer holds the missed message","live":{"actions":[{"do":"open","client":"ben","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ben","topic":"room:porch"}],"listen_ms":100},"expect":[{"subject":"rows","op":"match","value":{"payload.history.0.text":"It is raining"},"where":{"client":"ben","conn":2,"event":"joined"}},{"subject":"rows","op":"absent","where":{"client":"ben","conn":1,"event":"message"}}]}
step_3() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-3.4 Another message is posted
# plan: {"id":"SC-3.4","kind":"http","name":"Another message is posted","request":{"method":"POST","url":"{{base_url}}/rooms/porch/messages","body":{"json":{"from":"ana","text":"Now it stopped"}}},"expect":[{"subject":"status","op":"equals","value":201}]}
step_4() {
	ps_request 'POST' '{{base_url}}/rooms/porch/messages' \
		--header 'Content-Type: application/json' \
		--json '{"from":"ana","text":"Now it stopped"}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
}

# step: SC-3.5 It reaches Ben's second connection
# plan: {"id":"SC-3.5","kind":"live","name":"It reaches Ben's second connection","live":{},"expect":[{"subject":"rows","op":"match","value":{"payload.text":"Now it stopped"},"where":{"client":"ben","conn":2,"event":"message"}}]}
step_5() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1
ps_run step_4 'SC-3.4' 0 0 || exit 1
ps_run step_5 'SC-3.5' 0 0 || exit 1

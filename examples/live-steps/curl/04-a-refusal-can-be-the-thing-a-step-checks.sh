#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A refusal can be the thing a step checks
# plan: {"id":"SC-4","title":"A refusal can be the thing a step checks","covers":["REQ-2","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 The wrong key is refused with 403
# plan: {"id":"SC-4.1","kind":"live","name":"The wrong key is refused with 403","live":{"actions":[{"do":"open","client":"eve","url":"{{base_url}}/ws","query":[{"name":"name","value":"eve"},{"name":"key","value":"guess"}]}]},"expect":[{"subject":"rows","op":"match","value":{"payload.status":403,"payload.body.error":"wrong key"},"where":{"client":"eve","event":"refused"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-4.2 A topic Dot may not join is refused with a reason
# plan: {"id":"SC-4.2","kind":"live","name":"A topic Dot may not join is refused with a reason","live":{"actions":[{"do":"open","client":"dot","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"dot"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"dot","topic":"room:staff"}]},"expect":[{"subject":"rows","op":"match","value":{"payload.reason":"staff only"},"where":{"client":"dot","event":"join_refused"}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-4.3 Dot is removed from the chat
# plan: {"id":"SC-4.3","kind":"http","name":"Dot is removed from the chat","request":{"method":"DELETE","url":"{{base_url}}/members/dot"},"expect":[{"subject":"status","op":"equals","value":204}]}
step_3() {
	ps_request 'DELETE' '{{base_url}}/members/dot'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '204'
}

# step: SC-4.4 Dot's connection is closed with a reason
# plan: {"id":"SC-4.4","kind":"live","name":"Dot's connection is closed with a reason","live":{},"expect":[{"subject":"rows","op":"match","value":{"payload.by":"server","payload.code":1008,"payload.reason":"removed from the chat"},"where":{"client":"dot","event":"closed"}}]}
step_4() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1
ps_run step_4 'SC-4.4' 0 0 || exit 1

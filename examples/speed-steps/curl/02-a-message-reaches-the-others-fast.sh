#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A message reaches the others fast
# plan: {"id":"SC-2","title":"A message reaches the others fast","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Ana, Ben and Cam join a room
# plan: {"id":"SC-2.1","kind":"live","name":"Ana, Ben and Cam join a room","live":{"actions":[{"do":"open","client":"ana","url":"{{chat_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ana","topic":"room:speed"},{"do":"open","client":"ben","url":"{{chat_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ben","topic":"room:speed"},{"do":"open","client":"cam","url":"{{chat_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"cam"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"cam","topic":"room:speed"}]}}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.2 Ana's messages reach Ben and Cam
# plan: {"id":"SC-2.2","kind":"speed","name":"Ana's messages reach Ben and Cam","speed":{"message":{"client":"ana","topic":"room:speed","event":"say","payload":{"text":"message {{sample}}"},"to":["ben","cam"],"match":{"event":"message","payload.text":"message {{sample}}"}},"warmup":5},"expect":[{"subject":"p95","op":"at_most","value":100}]}
step_2() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.3 Every message was heard, the warm-up's too
# plan: {"id":"SC-2.3","kind":"live","name":"Every message was heard, the warm-up's too","live":{},"expect":[{"subject":"rows","op":"count","value":65,"where":{"client":"ben","event":"message"}}]}
step_3() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

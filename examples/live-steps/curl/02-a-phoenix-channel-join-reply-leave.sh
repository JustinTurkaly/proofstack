#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A Phoenix channel: join, reply, leave
# plan: {"id":"SC-2","title":"A Phoenix channel: join, reply, leave","covers":["REQ-1","REQ-2","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Ana and Ben join room:garden
# plan: {"id":"SC-2.1","kind":"live","name":"Ana and Ben join room:garden","live":{"actions":[{"do":"open","client":"ana","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ana","topic":"room:garden"},{"do":"open","client":"ben","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ben","topic":"room:garden"}]},"expect":[{"subject":"rows","op":"in_order","value":[{"event":"opened"},{"event":"joined","topic":"room:garden"}],"where":{"client":"ben"}},{"subject":"rows","op":"match","value":{"payload.name":"ben"},"where":{"client":"ana","event":"member_joined"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.2 Ana's message is answered and Ben hears it
# plan: {"id":"SC-2.2","kind":"live","name":"Ana's message is answered and Ben hears it","live":{"actions":[{"do":"send","client":"ana","topic":"room:garden","event":"say","payload":{"text":"The roses are out"}}]},"expect":[{"subject":"rows","op":"match","value":{"payload.status":"ok"},"where":{"client":"ana","reply_to":"say"}},{"subject":"rows","op":"match","value":{"payload.text":"The roses are out","payload.from":"ana"},"where":{"client":"ben","event":"message"}}],"capture":[{"name":"message_id","subject":"row","row":0,"column":"payload.response.id","where":{"client":"ana","reply_to":"say"}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.3 Ben leaves, and hears nothing said after that
# plan: {"id":"SC-2.3","kind":"live","name":"Ben leaves, and hears nothing said after that","live":{"actions":[{"do":"leave","client":"ben","topic":"room:garden"},{"do":"send","client":"ana","topic":"room:garden","event":"say","payload":{"text":"Mind the thorns"}}],"listen_ms":300},"expect":[{"subject":"rows","op":"exists","where":{"client":"ben","event":"left"}},{"subject":"rows","op":"match","value":{"payload.name":"ben"},"where":{"client":"ana","event":"member_left"}},{"subject":"rows","op":"exists","where":{"client":"ana","event":"message","payload.text":"Mind the thorns"}},{"subject":"rows","op":"absent","where":{"client":"ben","event":"message","payload.text":"Mind the thorns"}}]}
step_3() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

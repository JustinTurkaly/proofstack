#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Two people hear a message posted over HTTP, in order
# plan: {"id":"SC-1","title":"Two people hear a message posted over HTTP, in order","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Ana and Ben join the tea room, Cam joins the coffee room
# plan: {"id":"SC-1.1","kind":"live","name":"Ana and Ben join the tea room, Cam joins the coffee room","live":{"actions":[{"do":"open","client":"ana","url":"{{base_url}}/ws","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"ana","payload":{"join":"tea"}},{"do":"open","client":"ben","url":"{{base_url}}/ws","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"ben","payload":{"join":"tea"}},{"do":"open","client":"cam","url":"{{base_url}}/ws","query":[{"name":"name","value":"cam"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"cam","payload":{"join":"coffee"}}]},"expect":[{"subject":"rows","op":"match","value":{"payload.data.room":"tea"},"where":{"client":"ana","dir":"in","payload.type":"welcome"}},{"subject":"rows","op":"match","value":{"payload.data.room":"tea"},"where":{"client":"ben","dir":"in","payload.type":"welcome"}},{"subject":"rows","op":"match","value":{"payload.data.room":"coffee"},"where":{"client":"cam","dir":"in","payload.type":"welcome"}},{"subject":"rows","op":"match","value":{"payload.data.name":"ben"},"where":{"client":"ana","payload.type":"member_joined"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.2 Ana says two things
# plan: {"id":"SC-1.2","kind":"live","name":"Ana says two things","live":{"actions":[{"do":"send","client":"ana","payload":{"say":"The kettle is on"}},{"do":"send","client":"ana","payload":{"say":"Two minutes"}}]},"expect":[{"subject":"rows","op":"count","value":2,"where":{"client":"ben","payload.type":"message"}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.3 A third message is posted over HTTP
# plan: {"id":"SC-1.3","kind":"http","name":"A third message is posted over HTTP","request":{"method":"POST","url":"{{base_url}}/rooms/tea/messages","body":{"json":{"from":"dot","text":"Biscuits too"}}},"expect":[{"subject":"status","op":"equals","value":201}]}
step_3() {
	ps_request 'POST' '{{base_url}}/rooms/tea/messages' \
		--header 'Content-Type: application/json' \
		--json '{"from":"dot","text":"Biscuits too"}'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '201'
}

# step: SC-1.4 Ben hears all three in order, and Cam hears none
# plan: {"id":"SC-1.4","kind":"live","name":"Ben hears all three in order, and Cam hears none","live":{"listen_ms":300},"expect":[{"subject":"rows","op":"in_order","value":[{"payload.data.text":"The kettle is on"},{"payload.data.text":"Two minutes"},{"payload.data.text":"Biscuits too","payload.data.from":"dot"}],"where":{"client":"ben"}},{"subject":"rows","op":"count","value":3,"where":{"client":"ben","payload.type":"message"}},{"subject":"rows","op":"absent","where":{"client":"cam","payload.type":"message"}}]}
step_4() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

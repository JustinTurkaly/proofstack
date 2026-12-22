#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Two people and an agent talk
# plan: {"id":"SC-1","title":"Two people and an agent talk","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Ana, Ben and an agent join
# plan: {"id":"SC-1.1","kind":"live","name":"Ana, Ben and an agent join","live":{"actions":[{"do":"open","client":"ana","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"tea"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]},{"do":"open","client":"ben","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"tea"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]},{"do":"open","client":"helper","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"tea"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"},{"name":"kind","value":"agent"}]}]},"expect":[{"subject":"rows","op":"match","value":{"client":"ana","event":"joined","payload.who":"ben"}},{"subject":"rows","op":"match","value":{"client":"ben","event":"joined","payload.who":"ana"}},{"subject":"rows","op":"match","value":{"client":"ana","event":"joined","payload.who":"helper","payload.kind":"agent"}},{"subject":"rows","op":"match","value":{"client":"helper","event":"joined","payload.who":"ben"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.2 Everyone hears the other two
# plan: {"id":"SC-1.2","kind":"live","name":"Everyone hears the other two","live":{"actions":[{"do":"play","client":"ana","tone":440},{"do":"play","client":"ben","tone":1000},{"do":"play","client":"helper","tone":2000}]},"expect":[{"subject":"rows","op":"match","value":{"client":"ben","event":"heard","payload.who":"ana","payload.tone":440}},{"subject":"rows","op":"match","value":{"client":"helper","event":"heard","payload.who":"ana","payload.tone":440}},{"subject":"rows","op":"match","value":{"client":"ana","event":"heard","payload.who":"ben","payload.tone":1000}},{"subject":"rows","op":"match","value":{"client":"helper","event":"heard","payload.who":"ben","payload.tone":1000}},{"subject":"rows","op":"match","value":{"client":"ana","event":"heard","payload.who":"helper","payload.tone":2000}},{"subject":"rows","op":"match","value":{"client":"ben","event":"heard","payload.who":"helper","payload.tone":2000}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.3 The agent captions Ana, first a draft and then the final words
# plan: {"id":"SC-1.3","kind":"live","name":"The agent captions Ana, first a draft and then the final words","live":{"actions":[{"do":"send","client":"helper","topic":"lk.transcription","payload":{"who":"ana","text":"one tea please","final":false}},{"do":"send","client":"helper","topic":"lk.transcription","payload":{"who":"ana","text":"One tea, please.","final":true}}]},"expect":[{"subject":"rows","op":"in_order","value":[{"payload.text":"one tea please","payload.final":false},{"payload.text":"One tea, please.","payload.final":true}],"where":{"client":"ben","event":"caption","payload.who":"ana"}}]}
step_3() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.4 Ben leaves, and Ana is told
# plan: {"id":"SC-1.4","kind":"live","name":"Ben leaves, and Ana is told","live":{"actions":[{"do":"close","client":"ben"}]},"expect":[{"subject":"rows","op":"match","value":{"client":"ana","event":"left","payload.who":"ben"}}]}
step_4() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

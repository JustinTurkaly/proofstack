#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Joining with the app's own token
# plan: {"id":"SC-2","title":"Joining with the app's own token","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 The server makes a token for Cam
# plan: {"id":"SC-2.1","kind":"cli","name":"The server makes a token for Cam","cli":{"command":"sh","args":["-c","livekit-server create-join-token --keys \"callkey: $PROOFSTACK_VAR_call_secret\" --room cafe --identity cam | sed -n 's/^Token: *//p' | jq -R '{token: .}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.token","op":"exists"}],"capture":[{"name":"cam_token","subject":"json","path":"$.token"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'livekit-server create-join-token --keys "callkey: $PROOFSTACK_VAR_call_secret" --room cafe --identity cam | sed -n '\''s/^Token: *//p'\'' | jq -R '\''{token: .}'\'''
	ps_capture 'cam_token' json '.token'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.token' exists
}

# step: SC-2.2 Cam joins with it and hears Dot
# plan: {"id":"SC-2.2","kind":"live","name":"Cam joins with it and hears Dot","live":{"actions":[{"do":"open","client":"cam","url":"{{call_url}}","protocol":"livekit","query":[{"name":"token","value":"{{cam_token}}"}]},{"do":"open","client":"dot","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"cafe"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]},{"do":"play","client":"dot","tone":600}]},"expect":[{"subject":"rows","op":"match","value":{"client":"cam","event":"heard","payload.who":"dot","payload.tone":600}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

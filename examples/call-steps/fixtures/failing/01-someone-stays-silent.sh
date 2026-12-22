#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-1 Someone stays silent
# plan: {"id":"F-1","title":"Someone stays silent","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-1.1 Ana and Ben join
# plan: {"id":"F-1.1","kind":"live","name":"Ana and Ben join","live":{"actions":[{"do":"open","client":"ana","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"shed"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]},{"do":"open","client":"ben","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"shed"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]}]},"expect":[{"subject":"rows","op":"match","value":{"client":"ana","event":"joined","payload.who":"ben"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: F-1.2 Only Ana plays
# plan: {"id":"F-1.2","kind":"live","name":"Only Ana plays","live":{"actions":[{"do":"play","client":"ana","tone":440}],"timeout_ms":3000},"expect":[{"subject":"rows","op":"match","value":{"client":"ben","event":"heard","payload.who":"ana","payload.tone":440}},{"subject":"rows","op":"match","value":{"client":"ana","event":"heard","payload.who":"ben"}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-1.1' 0 0 || exit 1
ps_run step_2 'F-1.2' 0 0 || exit 1

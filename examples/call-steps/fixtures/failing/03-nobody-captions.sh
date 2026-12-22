#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-3 Nobody captions
# plan: {"id":"F-3","title":"Nobody captions","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-3.1 No caption comes
# plan: {"id":"F-3.1","kind":"live","name":"No caption comes","live":{"actions":[{"do":"open","client":"ana","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"barn"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]},{"do":"open","client":"ben","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"barn"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"{{call_secret}}"}]}],"timeout_ms":2500},"expect":[{"subject":"rows","op":"match","value":{"client":"ben","event":"caption","payload.who":"ana"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-3.1' 0 0 || exit 1

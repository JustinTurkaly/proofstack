#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-4 A channel that crashes
# plan: {"id":"F-4","title":"A channel that crashes","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-4.1 Ana crashes the channel
# plan: {"id":"F-4.1","kind":"live","name":"Ana crashes the channel","live":{"actions":[{"do":"open","client":"ana","url":"{{base_url}}/socket/websocket","protocol":"phoenix","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]},{"do":"join","client":"ana","topic":"room:shed"},{"do":"send","client":"ana","topic":"room:shed","event":"crash","payload":{}}],"listen_ms":300}}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-4.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-5 No server at all
# plan: {"id":"F-5","title":"No server at all","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-5.1 Ana connects to a port nothing listens on
# plan: {"id":"F-5.1","kind":"live","name":"Ana connects to a port nothing listens on","live":{"actions":[{"do":"open","client":"ana","url":"http://127.0.0.1:9/ws","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]}],"timeout_ms":1000}}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-5.1' 0 0 || exit 1

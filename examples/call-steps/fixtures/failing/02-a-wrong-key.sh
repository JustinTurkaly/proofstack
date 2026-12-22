#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-2 A wrong key
# plan: {"id":"F-2","title":"A wrong key","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-2.1 Eve joins with the wrong key
# plan: {"id":"F-2.1","kind":"live","name":"Eve joins with the wrong key","live":{"actions":[{"do":"open","client":"eve","url":"{{call_url}}","protocol":"livekit","query":[{"name":"room","value":"shed"},{"name":"api_key","value":"{{call_id}}"},{"name":"api_secret","value":"not-the-key-not-the-key-not-the-key"}]}]}}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-2.1' 0 0 || exit 1

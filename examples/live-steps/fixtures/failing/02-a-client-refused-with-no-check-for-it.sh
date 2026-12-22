#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-2 A client refused with no check for it
# plan: {"id":"F-2","title":"A client refused with no check for it","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-2.1 Eve connects with the wrong key
# plan: {"id":"F-2.1","kind":"live","name":"Eve connects with the wrong key","live":{"actions":[{"do":"open","client":"eve","url":"{{base_url}}/ws","query":[{"name":"name","value":"eve"},{"name":"key","value":"guess"}]}]}}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-2.1' 0 0 || exit 1

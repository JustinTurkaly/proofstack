#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-1 Too slow
# plan: {"id":"F-1","title":"Too slow","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-1.1 A 30 ms page has 10 ms to answer
# plan: {"id":"F-1.1","kind":"speed","name":"A 30 ms page has 10 ms to answer","speed":{"request":{"method":"GET","url":"{{base_url}}/slow"}},"expect":[{"subject":"p95","op":"at_most","value":10}]}
step_1() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-1.1' 0 0 || exit 1

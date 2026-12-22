#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-2 Fast, but failing
# plan: {"id":"F-2","title":"Fast, but failing","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-2.1 One request in four fails
# plan: {"id":"F-2.1","kind":"speed","name":"One request in four fails","speed":{"request":{"method":"GET","url":"{{base_url}}/flaky"}},"expect":[{"subject":"p50","op":"at_most","value":100}]}
step_1() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-2.1' 0 0 || exit 1

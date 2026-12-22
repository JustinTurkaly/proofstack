#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 One busy round doesn't fail a plan
# plan: {"id":"SC-3","title":"One busy round doesn't fail a plan","covers":["REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 The page is slow for one round of three
# plan: {"id":"SC-3.1","kind":"speed","name":"The page is slow for one round of three","speed":{"request":{"method":"GET","url":"{{base_url}}/busy"}},"expect":[{"subject":"p50","op":"at_most","value":30}]}
step_1() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

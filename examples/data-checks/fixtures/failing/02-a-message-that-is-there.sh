#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-2 A message that is there
# plan: {"id":"F-2","title":"A message that is there","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-2.1 No message is keyed 212
# plan: {"id":"F-2.1","kind":"data","name":"No message is keyed 212","data":{"store":"pulsar","connection":"bus_admin","topic":"orders"},"expect":[{"subject":"rows","op":"absent","where":{"key":"212"}}]}
step_1() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-2.1' 0 0 || exit 1

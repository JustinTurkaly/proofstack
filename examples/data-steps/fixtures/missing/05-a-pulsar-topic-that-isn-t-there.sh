#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: M-5 A Pulsar topic that isn't there
# plan: {"id":"M-5","title":"A Pulsar topic that isn't there","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: M-5.1 Read a topic no one made
# plan: {"id":"M-5.1","kind":"data","name":"Read a topic no one made","data":{"store":"pulsar","connection":"bus_admin","topic":"no-such-topic"},"expect":[{"subject":"row_count","op":"equals","value":0}]}
step_1() {
	echo "a data step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'M-5.1' 0 0 || exit 1

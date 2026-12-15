#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-3 An order that never comes
# plan: {"id":"F-3","title":"An order that never comes","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-3.1 Order 99999 lands
# plan: {"id":"F-3.1","kind":"sql","name":"Order 99999 lands","sql":{"connection":"db_url","query":"select id, item from orders where id = 99999"},"expect":[{"subject":"rows","op":"exists"}],"eventually":{"timeout_ms":1500,"interval_ms":300}}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-3.1' 0 0 || exit 1

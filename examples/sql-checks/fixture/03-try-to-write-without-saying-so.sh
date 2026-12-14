#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Try to write without saying so
# plan: {"id":"SC-3","title":"Try to write without saying so","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Insert a note in a read-only step
# plan: {"id":"SC-3.1","kind":"sql","name":"Insert a note in a read-only step","sql":{"connection":"db","query":"insert into proofstack_notes (body) values ($1)","params":["should not be saved"]},"expect":[{"subject":"row_count","op":"equals","value":0}]}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

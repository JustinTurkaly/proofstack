#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Check a row that is not there
# plan: {"id":"SC-2","title":"Check a row that is not there","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Look up a note nobody wrote
# plan: {"id":"SC-2.1","kind":"sql","name":"Look up a note nobody wrote","sql":{"connection":"db","query":"select id, body from proofstack_notes where body = $1","params":["nobody wrote this"]},"expect":[{"subject":"row_count","op":"equals","value":1}]}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

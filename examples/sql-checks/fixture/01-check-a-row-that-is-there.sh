#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Check a row that is there
# plan: {"id":"SC-1","title":"Check a row that is there","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Look up the note
# plan: {"id":"SC-1.1","kind":"sql","name":"Look up the note","sql":{"connection":"db","query":"select id, body from proofstack_notes where body = $1 order by id limit 1","params":["hello from proofstack"]},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"body","op":"equals","value":"hello from proofstack"}]}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-1 The wrong item
# plan: {"id":"F-1","title":"The wrong item","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-1.1 Order 210 is a teapot
# plan: {"id":"F-1.1","kind":"sql","name":"Order 210 is a teapot","sql":{"connection":"db_url","query":"select id, item from orders where id = 210"},"expect":[{"subject":"rows","op":"match","value":{"id":210,"item":"teapot"}}]}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-1.1' 0 0 || exit 1

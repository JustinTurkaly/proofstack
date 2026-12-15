#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Late fees
# plan: {"id":"SC-1","title":"Late fees","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 A book on time costs nothing
# plan: {"id":"SC-1.1","kind":"cli","name":"A book on time costs nothing","cli":{"command":"python3","args":["cli.py","fee","0"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fee_cents","op":"equals","value":0}]}
step_1() {
	ps_cli 'python3' \
		--arg 'cli.py' \
		--arg 'fee' \
		--arg '0'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fee_cents' equals '0'
}

# step: SC-1.2 One day late costs 25 cents
# plan: {"id":"SC-1.2","kind":"cli","name":"One day late costs 25 cents","cli":{"command":"python3","args":["cli.py","fee","1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fee_cents","op":"equals","value":25}]}
step_2() {
	ps_cli 'python3' \
		--arg 'cli.py' \
		--arg 'fee' \
		--arg '1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fee_cents' equals '25'
}

# step: SC-1.3 Three days late costs 75 cents
# plan: {"id":"SC-1.3","kind":"cli","name":"Three days late costs 75 cents","cli":{"command":"python3","args":["cli.py","fee","3"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fee_cents","op":"equals","value":75}]}
step_3() {
	ps_cli 'python3' \
		--arg 'cli.py' \
		--arg 'fee' \
		--arg '3'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fee_cents' equals '75'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

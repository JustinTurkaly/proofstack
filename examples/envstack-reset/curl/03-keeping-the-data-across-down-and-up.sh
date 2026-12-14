#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Keeping the data across down and up
# plan: {"id":"SC-3","title":"Keeping the data across down and up","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Take the stack down, keeping the data
# plan: {"id":"SC-3.1","kind":"cli","name":"Take the stack down, keeping the data","cli":{"command":"envstack","args":["down","--json","--keep-data","--file","examples/envstack-reset/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kept_data","op":"equals","value":true}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--json' \
		--arg '--keep-data' \
		--arg '--file' \
		--arg 'examples/envstack-reset/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kept_data' equals 'true'
}

# step: SC-3.2 Start it again and read the counts
# plan: {"id":"SC-3.2","kind":"cli","name":"Start it again and read the counts","cli":{"command":"sh","args":["-c","envstack up --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_notes_url/notes\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":2"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack up --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_notes_url/notes"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":2"'
}

# step: SC-3.3 Reset to the first reset point
# plan: {"id":"SC-3.3","kind":"cli","name":"Reset to the first reset point","cli":{"command":"sh","args":["-c","envstack reset --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_notes_url/notes\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":1"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack reset --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_notes_url/notes"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":1"'
}

# step: SC-3.4 Take the stack down for good
# plan: {"id":"SC-3.4","kind":"cli","name":"Take the stack down for good","cli":{"command":"sh","args":["-c","envstack down --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && test ! -e examples/envstack-reset/stack/.envstack/main/points && echo points removed"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"points removed"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && test ! -e examples/envstack-reset/stack/.envstack/main/points && echo points removed'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"points removed"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1
ps_run step_4 'SC-3.4' 0 0 || exit 1

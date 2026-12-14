#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Snapshots by name
# plan: {"id":"SC-2","title":"Snapshots by name","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Add a note and save point one_more
# plan: {"id":"SC-2.1","kind":"cli","name":"Add a note and save point one_more","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS -X POST \"$PROOFSTACK_VAR_notes_url/notes?text=second\" >/dev/null' && envstack data snapshot one_more --json --file examples/envstack-reset/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.reset.point","op":"equals","value":"one_more"},{"subject":"json","path":"$.reset.action","op":"equals","value":"saved"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS -X POST "$PROOFSTACK_VAR_notes_url/notes?text=second" >/dev/null'\'' && envstack data snapshot one_more --json --file examples/envstack-reset/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.reset.point' equals '"one_more"'
	ps_expect json '.reset.action' equals '"saved"'
}

# step: SC-2.2 Reset again
# plan: {"id":"SC-2.2","kind":"cli","name":"Reset again","cli":{"command":"sh","args":["-c","envstack reset --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_notes_url/notes\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":1"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack reset --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_notes_url/notes"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":1"'
}

# step: SC-2.3 Restore point one_more
# plan: {"id":"SC-2.3","kind":"cli","name":"Restore point one_more","cli":{"command":"sh","args":["-c","envstack data restore one_more --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_notes_url/notes\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":2"},{"subject":"stdout","op":"contains","value":"\"added\":1"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data restore one_more --file examples/envstack-reset/stack/envstack.yaml >/dev/null 2>&1 && envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_notes_url/notes"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":2"'
	ps_expect stdout '' contains '"\"added\":1"'
}

# step: SC-2.4 Restore a point that doesn't exist
# plan: {"id":"SC-2.4","kind":"cli","name":"Restore a point that doesn't exist","cli":{"command":"envstack","args":["data","restore","nope","--json","--file","examples/envstack-reset/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"has no point nope"},{"subject":"json","path":"$.error.fix","op":"contains","value":"data snapshot nope"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'restore' \
		--arg 'nope' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-reset/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"has no point nope"'
	ps_expect json '.error.fix' contains '"data snapshot nope"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1

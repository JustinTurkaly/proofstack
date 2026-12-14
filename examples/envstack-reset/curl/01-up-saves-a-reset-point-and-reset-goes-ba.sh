#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Up saves a reset point, and reset goes back to it
# plan: {"id":"SC-1","title":"Up saves a reset point, and reset goes back to it","covers":["REQ-1","REQ-2","REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the stack and save the reset point
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the stack and save the reset point","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-reset/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.reset.point","op":"equals","value":"reset"},{"subject":"json","path":"$.reset.action","op":"equals","value":"saved"},{"subject":"json","path":"$.reset.stores[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.reset.stores[0].kind","op":"equals","value":"redis"},{"subject":"json","path":"$.reset.stores[0].state","op":"equals","value":"saved"},{"subject":"json","path":"$.reset.stores[1].name","op":"equals","value":"db"},{"subject":"json","path":"$.reset.stores[1].kind","op":"equals","value":"postgres"},{"subject":"json","path":"$.reset.stores[1].state","op":"equals","value":"saved"},{"subject":"json","path":"$.reset.stores[1].databases[0]","op":"equals","value":"notes"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-reset/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.reset.point' equals '"reset"'
	ps_expect json '.reset.action' equals '"saved"'
	ps_expect json '.reset.stores[0].name' equals '"cache"'
	ps_expect json '.reset.stores[0].kind' equals '"redis"'
	ps_expect json '.reset.stores[0].state' equals '"saved"'
	ps_expect json '.reset.stores[1].name' equals '"db"'
	ps_expect json '.reset.stores[1].kind' equals '"postgres"'
	ps_expect json '.reset.stores[1].state' equals '"saved"'
	ps_expect json '.reset.stores[1].databases[0]' equals '"notes"'
}

# step: SC-1.2 Add a note
# plan: {"id":"SC-1.2","kind":"cli","name":"Add a note","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS -X POST \"$PROOFSTACK_VAR_notes_url/notes?text=first\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":2"},{"subject":"stdout","op":"contains","value":"\"added\":1"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS -X POST "$PROOFSTACK_VAR_notes_url/notes?text=first"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":2"'
	ps_expect stdout '' contains '"\"added\":1"'
}

# step: SC-1.3 Reset the stores without restarting the service
# plan: {"id":"SC-1.3","kind":"cli","name":"Reset the stores without restarting the service","cli":{"command":"sh","args":["-c","s=examples/envstack-reset/stack/.envstack/main/state.json; p=$(jq .services[0].pid \"$s\"); envstack reset --json --file examples/envstack-reset/stack/envstack.yaml; c=$?; [ \"$(jq .services[0].pid \"$s\")\" = \"$p\" ] || exit 9; exit $c"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.reset.action","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.stores[0].state","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.stores[1].closed_connections","op":"at_least","value":1},{"subject":"json","path":"$.reset.stores[1].state","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.took_ms","op":"less_than","value":30000},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 's=examples/envstack-reset/stack/.envstack/main/state.json; p=$(jq .services[0].pid "$s"); envstack reset --json --file examples/envstack-reset/stack/envstack.yaml; c=$?; [ "$(jq .services[0].pid "$s")" = "$p" ] || exit 9; exit $c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.reset.action' equals '"restored"'
	ps_expect json '.reset.stores[0].state' equals '"restored"'
	ps_expect json '.reset.stores[1].closed_connections' at_least '1'
	ps_expect json '.reset.stores[1].state' equals '"restored"'
	ps_expect json '.reset.took_ms' less_than '30000'
	ps_expect json '.services[0].state' equals '"healthy"'
}

# step: SC-1.4 Read the counts after reset
# plan: {"id":"SC-1.4","kind":"cli","name":"Read the counts after reset","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_notes_url/notes\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"notes\":1"},{"subject":"stdout","op":"contains","value":"\"added\":0"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-reset/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_notes_url/notes"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"notes\":1"'
	ps_expect stdout '' contains '"\"added\":0"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

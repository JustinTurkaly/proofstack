#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The lock, starting again and taking one instance down
# plan: {"id":"SC-2","title":"The lock, starting again and taking one instance down","covers":["REQ-3","REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Take instance b down while up is still changing it
# plan: {"id":"SC-2.1","kind":"cli","name":"Take instance b down while up is still changing it","cli":{"command":"sh","args":["-c","envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto >/dev/null 2>&1 & sleep 0.5; ENVSTACK_LOCK_WAIT=0s envstack down --json --file examples/envstack-instances/stack/envstack.yaml --instance b; c=$?; wait; exit $c"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"starts_with","value":"another envstack command is changing instance b: pid "},{"subject":"json","path":"$.error.message","op":"contains","value":"envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto >/dev/null 2>&1 & sleep 0.5; ENVSTACK_LOCK_WAIT=0s envstack down --json --file examples/envstack-instances/stack/envstack.yaml --instance b; c=$?; wait; exit $c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' starts_with '"another envstack command is changing instance b: pid "'
	ps_expect json '.error.message' contains '"envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto"'
}

# step: SC-2.2 Start instance b again and compare its addresses
# plan: {"id":"SC-2.2","kind":"cli","name":"Start instance b again and compare its addresses","cli":{"command":"sh","args":["-c","s=examples/envstack-instances/stack/.envstack/b/state.json; before=$(jq -c .urls \"$s\"); envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto >/dev/null 2>&1 || exit 1; after=$(jq -c .urls \"$s\"); if [ \"$before\" = \"$after\" ]; then echo \"same addresses: $after\"; else echo \"moved: $before to $after\"; fi"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"starts_with","value":"same addresses: {"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 's=examples/envstack-instances/stack/.envstack/b/state.json; before=$(jq -c .urls "$s"); envstack up --file examples/envstack-instances/stack/envstack.yaml --instance b --ports auto >/dev/null 2>&1 || exit 1; after=$(jq -c .urls "$s"); if [ "$before" = "$after" ]; then echo "same addresses: $after"; else echo "moved: $before to $after"; fi'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' starts_with '"same addresses: {"'
}

# step: SC-2.3 Stop instance a
# plan: {"id":"SC-2.3","kind":"cli","name":"Stop instance a","cli":{"command":"envstack","args":["down","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","a"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.instance","op":"equals","value":"a"},{"subject":"json","path":"$.compose","op":"equals","value":"removed"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'a'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.instance' equals '"a"'
	ps_expect json '.compose' equals '"removed"'
}

# step: SC-2.4 Check instance b
# plan: {"id":"SC-2.4","kind":"cli","name":"Check instance b","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","b"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'b'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.services[0].state' equals '"healthy"'
}

# step: SC-2.5 Stop instance b
# plan: {"id":"SC-2.5","kind":"cli","name":"Stop instance b","cli":{"command":"envstack","args":["down","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","b"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.instance","op":"equals","value":"b"}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'b'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.instance' equals '"b"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1

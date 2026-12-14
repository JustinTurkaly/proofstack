#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Down stops everything it started
# plan: {"id":"SC-3","title":"Down stops everything it started","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Stop instance proof
# plan: {"id":"SC-3.1","kind":"cli","name":"Stop instance proof","cli":{"command":"envstack","args":["down","--json","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stopped_services[0]","op":"equals","value":"hello"},{"subject":"json","path":"$.compose","op":"equals","value":"removed"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stopped_services[0]' equals '"hello"'
	ps_expect json '.compose' equals '"removed"'
}

# step: SC-3.2 Ask Docker for the project's containers
# plan: {"id":"SC-3.2","kind":"cli","name":"Ask Docker for the project's containers","cli":{"command":"bash","args":["-c","test -z \"$(docker ps -aq --filter label=com.docker.compose.project=hello-proof)\" && echo none left"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"none left"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'test -z "$(docker ps -aq --filter label=com.docker.compose.project=hello-proof)" && echo none left'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"none left"'
}

# step: SC-3.3 Ask for the status after down
# plan: {"id":"SC-3.3","kind":"cli","name":"Ask for the status after down","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.running","op":"equals","value":false}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.running' equals 'false'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Instance names
# plan: {"id":"SC-3","title":"Instance names","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Ask for the status of the auto-named instance
# plan: {"id":"SC-3.1","kind":"cli","name":"Ask for the status of the auto-named instance","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","auto"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.instance","op":"equals","value":"proofstack"},{"subject":"json","path":"$.running","op":"equals","value":false}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'auto'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.instance' equals '"proofstack"'
	ps_expect json '.running' equals 'false'
}

# step: SC-3.2 Ask for the status of an instance named with capitals
# plan: {"id":"SC-3.2","kind":"cli","name":"Ask for the status of an instance named with capitals","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","Bad_Name"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"instance \"Bad_Name\" isn't a usable name"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'Bad_Name'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"instance \"Bad_Name\" isn'\''t a usable name"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

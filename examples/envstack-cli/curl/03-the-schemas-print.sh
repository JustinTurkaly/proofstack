#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The schemas print
# plan: {"id":"SC-3","title":"The schemas print","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Print the stack file schema
# plan: {"id":"SC-3.1","kind":"cli","name":"Print the stack file schema","cli":{"command":"envstack","args":["schema","stack"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.title","op":"equals","value":"Envstack stack file"},{"subject":"json","path":"$.type","op":"equals","value":"object"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'stack'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.title' equals '"Envstack stack file"'
	ps_expect json '.type' equals '"object"'
}

# step: SC-3.2 Ask for a schema that doesn't exist
# plan: {"id":"SC-3.2","kind":"cli","name":"Ask for a schema that doesn't exist","cli":{"command":"envstack","args":["schema","dataset","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.fix","op":"contains","value":"report"},{"subject":"json","path":"$.error.fix","op":"contains","value":"stack"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'dataset' \
		--arg '--json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.fix' contains '"report"'
	ps_expect json '.error.fix' contains '"stack"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

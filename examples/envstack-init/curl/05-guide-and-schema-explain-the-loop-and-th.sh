#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 guide and schema explain the loop and the files
# plan: {"id":"SC-5","title":"guide and schema explain the loop and the files","covers":["REQ-7","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Count the guide's lines
# plan: {"id":"SC-5.1","kind":"cli","name":"Count the guide's lines","cli":{"command":"bash","args":["-c","set -o pipefail; envstack guide | wc -l | awk '{ print ($1 < 30) ? \"short\" : \"long\" }'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"short"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack guide | wc -l | awk '\''{ print ($1 < 30) ? "short" : "long" }'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"short"'
}

# step: SC-5.2 Print the guide
# plan: {"id":"SC-5.2","kind":"cli","name":"Print the guide","cli":{"command":"envstack","args":["guide"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"envstack up"},{"subject":"stdout","op":"contains","value":"envstack down"},{"subject":"stdout","op":"contains","value":"Exit codes"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'guide'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"envstack up"'
	ps_expect stdout '' contains '"envstack down"'
	ps_expect stdout '' contains '"Exit codes"'
}

# step: SC-5.3 Print the stack file schema
# plan: {"id":"SC-5.3","kind":"cli","name":"Print the stack file schema","cli":{"command":"envstack","args":["schema","stack"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"schema/envstack/stack.v1.json"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'stack'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"schema/envstack/stack.v1.json"'
}

# step: SC-5.4 Print the report schema
# plan: {"id":"SC-5.4","kind":"cli","name":"Print the report schema","cli":{"command":"envstack","args":["schema","report"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"schema/envstack/report.v1.json"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'report'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"schema/envstack/report.v1.json"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1
ps_run step_3 'SC-5.3' 0 0 || exit 1
ps_run step_4 'SC-5.4' 0 0 || exit 1

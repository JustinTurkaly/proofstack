#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The hook can be turned off or kept to the checks
# plan: {"id":"SC-2","title":"The hook can be turned off or kept to the checks","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the hook turned off
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the hook turned off","cli":{"command":"envstack","args":["hook","session-start","--json","--file","examples/envstack-doctor/stack/envstack.yaml"],"env":[{"name":"ENVSTACK_SESSION_START","value":"off"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.state","op":"equals","value":"skipped"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'hook' \
		--arg 'session-start' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml' \
		--env 'ENVSTACK_SESSION_START=off'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.state' equals '"skipped"'
}

# step: SC-2.2 Run the hook for the checks only
# plan: {"id":"SC-2.2","kind":"cli","name":"Run the hook for the checks only","cli":{"command":"envstack","args":["hook","session-start","--json","--file","examples/envstack-doctor/stack/envstack.yaml"],"env":[{"name":"ENVSTACK_SESSION_START","value":"doctor"},{"name":"DOCTOR_DB_PASSWORD","value":"dev"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.state","op":"equals","value":"checked"},{"subject":"json","path":"$.doctor.stack","op":"equals","value":"doctor-demo"},{"subject":"json","path":"$.doctor.checks[0].id","op":"equals","value":"stack-file"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'hook' \
		--arg 'session-start' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml' \
		--env 'ENVSTACK_SESSION_START=doctor' \
		--env 'DOCTOR_DB_PASSWORD=dev'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.state' equals '"checked"'
	ps_expect json '.doctor.stack' equals '"doctor-demo"'
	ps_expect json '.doctor.checks[0].id' equals '"stack-file"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

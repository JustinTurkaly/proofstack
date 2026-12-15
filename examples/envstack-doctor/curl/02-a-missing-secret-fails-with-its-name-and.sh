#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A missing secret fails with its name and a fix
# plan: {"id":"SC-2","title":"A missing secret fails with its name and a fix","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run doctor as JSON without the secret
# plan: {"id":"SC-2.1","kind":"cli","name":"Run doctor as JSON without the secret","cli":{"command":"env","args":["-u","DOCTOR_DB_PASSWORD","envstack","doctor","--json","--file","examples/envstack-doctor/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.failed","op":"at_least","value":1}]}
step_1() {
	ps_cli 'env' \
		--arg '-u' \
		--arg 'DOCTOR_DB_PASSWORD' \
		--arg 'envstack' \
		--arg 'doctor' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.failed' at_least '1'
}

# step: SC-2.2 Read the failing env vars check
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the failing env vars check","cli":{"command":"bash","args":["-c","env -u DOCTOR_DB_PASSWORD envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -r '.checks[] | select(.id == \"env\") | .status, .detail, (.fix | length > 0)'"]},"expect":[{"subject":"stdout","op":"equals","value":"fail\nnot set: DOCTOR_DB_PASSWORD\ntrue\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'env -u DOCTOR_DB_PASSWORD envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -r '\''.checks[] | select(.id == "env") | .status, .detail, (.fix | length > 0)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"fail\nnot set: DOCTOR_DB_PASSWORD\ntrue\n"'
}

# step: SC-2.3 Run doctor as text without the secret
# plan: {"id":"SC-2.3","kind":"cli","name":"Run doctor as text without the secret","cli":{"command":"env","args":["-u","DOCTOR_DB_PASSWORD","envstack","doctor","--file","examples/envstack-doctor/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"stdout","op":"contains","value":"FAIL  env vars    not set: DOCTOR_DB_PASSWORD"},{"subject":"stdout","op":"contains","value":"fix: export them before envstack up"}]}
step_3() {
	ps_cli 'env' \
		--arg '-u' \
		--arg 'DOCTOR_DB_PASSWORD' \
		--arg 'envstack' \
		--arg 'doctor' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect stdout '' contains '"FAIL  env vars    not set: DOCTOR_DB_PASSWORD"'
	ps_expect stdout '' contains '"fix: export them before envstack up"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

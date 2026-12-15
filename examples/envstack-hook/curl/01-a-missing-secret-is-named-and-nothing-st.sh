#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A missing secret is named and nothing starts
# plan: {"id":"SC-1","title":"A missing secret is named and nothing starts","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the hook as JSON without the secret
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the hook as JSON without the secret","cli":{"command":"bash","args":["-c","set -o pipefail; env -u DOCTOR_DB_PASSWORD -u ENVSTACK_SESSION_START envstack hook session-start --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '{state, stack, named: any(.problems[]; contains(\"not set: DOCTOR_DB_PASSWORD\"))}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"{\"state\":\"not_started\",\"stack\":\"doctor-demo\",\"named\":true}\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; env -u DOCTOR_DB_PASSWORD -u ENVSTACK_SESSION_START envstack hook session-start --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '\''{state, stack, named: any(.problems[]; contains("not set: DOCTOR_DB_PASSWORD"))}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"{\"state\":\"not_started\",\"stack\":\"doctor-demo\",\"named\":true}\n"'
}

# step: SC-1.2 Run the hook as text without the secret
# plan: {"id":"SC-1.2","kind":"cli","name":"Run the hook as text without the secret","cli":{"command":"env","args":["-u","DOCTOR_DB_PASSWORD","-u","ENVSTACK_SESSION_START","envstack","hook","session-start","--file","examples/envstack-doctor/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"doctor-demo isn't running: env vars failed the doctor's check."},{"subject":"stdout","op":"contains","value":"Fix: export them before envstack up"}]}
step_2() {
	ps_cli 'env' \
		--arg '-u' \
		--arg 'DOCTOR_DB_PASSWORD' \
		--arg '-u' \
		--arg 'ENVSTACK_SESSION_START' \
		--arg 'envstack' \
		--arg 'hook' \
		--arg 'session-start' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"doctor-demo isn'\''t running: env vars failed the doctor'\''s check."'
	ps_expect stdout '' contains '"Fix: export them before envstack up"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

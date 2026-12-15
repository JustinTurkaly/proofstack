#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Every check comes back in one JSON document
# plan: {"id":"SC-1","title":"Every check comes back in one JSON document","covers":["REQ-1","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run doctor as JSON with the secret set
# plan: {"id":"SC-1.1","kind":"cli","name":"Run doctor as JSON with the secret set","cli":{"command":"envstack","args":["doctor","--json","--file","examples/envstack-doctor/stack/envstack.yaml"],"env":[{"name":"DOCTOR_DB_PASSWORD","value":"dev"}]},"expect":[{"subject":"json","path":"$.stack","op":"equals","value":"doctor-demo"},{"subject":"json","path":"$.passed","op":"exists"},{"subject":"json","path":"$.warnings","op":"exists"},{"subject":"json","path":"$.failed","op":"exists"},{"subject":"json","path":"$.checks[0].id","op":"equals","value":"stack-file"},{"subject":"json","path":"$.checks[0].status","op":"equals","value":"pass"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'doctor' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-doctor/stack/envstack.yaml' \
		--env 'DOCTOR_DB_PASSWORD=dev'
	[ "${1:-}" != request ] || return 0
	ps_expect json '.stack' equals '"doctor-demo"'
	ps_expect json '.passed' exists
	ps_expect json '.warnings' exists
	ps_expect json '.failed' exists
	ps_expect json '.checks[0].id' equals '"stack-file"'
	ps_expect json '.checks[0].status' equals '"pass"'
}

# step: SC-1.2 List the checks in order, each with a status
# plan: {"id":"SC-1.2","kind":"cli","name":"List the checks in order, each with a status","cli":{"command":"bash","args":["-c","set -o pipefail; envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '[.checks[].id], ([.checks[] | select(.status == \"pass\" or .status == \"warn\" or .status == \"fail\")] | length)'"],"env":[{"name":"DOCTOR_DB_PASSWORD","value":"dev"}]},"expect":[{"subject":"stdout","op":"equals","value":"[\"stack-file\",\"go\",\"docker\",\"git\",\"hurl\",\"curl\",\"jq\",\"node\",\"proofstack\",\"env\",\"ports\"]\n11\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '\''[.checks[].id], ([.checks[] | select(.status == "pass" or .status == "warn" or .status == "fail")] | length)'\''' \
		--env 'DOCTOR_DB_PASSWORD=dev'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"[\"stack-file\",\"go\",\"docker\",\"git\",\"hurl\",\"curl\",\"jq\",\"node\",\"proofstack\",\"env\",\"ports\"]\n11\n"'
}

# step: SC-1.3 Read the env vars check
# plan: {"id":"SC-1.3","kind":"cli","name":"Read the env vars check","cli":{"command":"bash","args":["-c","envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '.checks[] | select(.id == \"env\") | [.status, .detail]'"],"env":[{"name":"DOCTOR_DB_PASSWORD","value":"dev"}]},"expect":[{"subject":"stdout","op":"equals","value":"[\"pass\",\"all set: DOCTOR_DB_PASSWORD\"]\n"}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'envstack doctor --json --file examples/envstack-doctor/stack/envstack.yaml | jq -c '\''.checks[] | select(.id == "env") | [.status, .detail]'\''' \
		--env 'DOCTOR_DB_PASSWORD=dev'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"[\"pass\",\"all set: DOCTOR_DB_PASSWORD\"]\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

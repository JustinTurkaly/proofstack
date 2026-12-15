#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A repo with no compose file reaches a healthy stack
# plan: {"id":"SC-4","title":"A repo with no compose file reaches a healthy stack","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Draft the stack with init on a copy of the notes repo
# plan: {"id":"SC-4.1","kind":"cli","name":"Draft the stack with init on a copy of the notes repo","cli":{"command":"bash","args":["-c","set -o pipefail; rm -rf /tmp/onboard-notes && cp -r examples/envstack-init/repos/notes /tmp/onboard-notes && envstack init --json --dir /tmp/onboard-notes | jq -c '{written: (.written | map(split(\"/\") | last)), new_compose, errors: .lint.errors}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.written","op":"equals","value":["compose.yaml","envstack.yaml"]},{"subject":"json","path":"$.new_compose","op":"equals","value":true},{"subject":"json","path":"$.errors","op":"equals","value":0}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; rm -rf /tmp/onboard-notes && cp -r examples/envstack-init/repos/notes /tmp/onboard-notes && envstack init --json --dir /tmp/onboard-notes | jq -c '\''{written: (.written | map(split("/") | last)), new_compose, errors: .lint.errors}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.written' equals '["compose.yaml","envstack.yaml"]'
	ps_expect json '.new_compose' equals 'true'
	ps_expect json '.errors' equals '0'
}

# step: SC-4.2 Bring the drafted stack up
# plan: {"id":"SC-4.2","kind":"cli","name":"Bring the drafted stack up","cli":{"command":"bash","args":["-c","set -o pipefail; envstack up --json --file /tmp/onboard-notes/envstack.yaml | jq -c '{healthy, failed: [.dependencies[]?, .services[]?, .surfaces[]? | select(.state == \"failed\")] | length}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.failed","op":"equals","value":0}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack up --json --file /tmp/onboard-notes/envstack.yaml | jq -c '\''{healthy, failed: [.dependencies[]?, .services[]?, .surfaces[]? | select(.state == "failed")] | length}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.failed' equals '0'
}

# step: SC-4.3 Check health
# plan: {"id":"SC-4.3","kind":"cli","name":"Check health","cli":{"command":"bash","args":["-c","set -o pipefail; envstack health --json --file /tmp/onboard-notes/envstack.yaml | jq -c '{healthy}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack health --json --file /tmp/onboard-notes/envstack.yaml | jq -c '\''{healthy}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-4.4 Take it down
# plan: {"id":"SC-4.4","kind":"cli","name":"Take it down","cli":{"command":"bash","args":["-c","set -o pipefail; envstack down --json --file /tmp/onboard-notes/envstack.yaml >/dev/null && rm -rf /tmp/onboard-notes && echo '{\"down\":true}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.down","op":"equals","value":true}]}
step_4() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack down --json --file /tmp/onboard-notes/envstack.yaml >/dev/null && rm -rf /tmp/onboard-notes && echo '\''{"down":true}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.down' equals 'true'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1
ps_run step_4 'SC-4.4' 0 0 || exit 1

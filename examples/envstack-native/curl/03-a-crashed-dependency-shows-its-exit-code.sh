#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A crashed dependency shows its exit code and last log lines
# plan: {"id":"SC-3","title":"A crashed dependency shows its exit code and last log lines","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Start the crashing stack and read status after the crash
# plan: {"id":"SC-3.1","kind":"cli","name":"Start the crashing stack and read status after the crash","cli":{"command":"bash","args":["-c","set -o pipefail; envstack up --driver native --instance plan-broken --file examples/envstack-native/stack/broken.yaml >/dev/null 2>&1; sleep 5; envstack status --json --instance plan-broken --file examples/envstack-native/stack/broken.yaml | jq -c '.dependencies[0] | [.state, .exit_code, (.log_tail | last)]'"]},"expect":[{"subject":"stdout","op":"equals","value":"[\"failed\",7,\"disk full, giving up\"]\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack up --driver native --instance plan-broken --file examples/envstack-native/stack/broken.yaml >/dev/null 2>&1; sleep 5; envstack status --json --instance plan-broken --file examples/envstack-native/stack/broken.yaml | jq -c '\''.dependencies[0] | [.state, .exit_code, (.log_tail | last)]'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"[\"failed\",7,\"disk full, giving up\"]\n"'
}

# step: SC-3.2 Check health
# plan: {"id":"SC-3.2","kind":"cli","name":"Check health","cli":{"command":"envstack","args":["health","--json","--instance","plan-broken","--file","examples/envstack-native/stack/broken.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.dependencies[0].exit_code","op":"equals","value":7}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--instance' \
		--arg 'plan-broken' \
		--arg '--file' \
		--arg 'examples/envstack-native/stack/broken.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.dependencies[0].state' equals '"failed"'
	ps_expect json '.dependencies[0].exit_code' equals '7'
}

# step: SC-3.3 Stop the crashed stack
# plan: {"id":"SC-3.3","kind":"cli","name":"Stop the crashed stack","cli":{"command":"bash","args":["-c","set -o pipefail; envstack down --instance plan-broken --file examples/envstack-native/stack/broken.yaml >/dev/null 2>&1; envstack status --json --instance plan-broken --file examples/envstack-native/stack/broken.yaml | jq .running"]},"expect":[{"subject":"stdout","op":"equals","value":"false\n"}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack down --instance plan-broken --file examples/envstack-native/stack/broken.yaml >/dev/null 2>&1; envstack status --json --instance plan-broken --file examples/envstack-native/stack/broken.yaml | jq .running'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"false\n"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

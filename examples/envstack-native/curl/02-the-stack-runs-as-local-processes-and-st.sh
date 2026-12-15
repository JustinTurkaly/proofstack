#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The stack runs as local processes and stops cleanly
# plan: {"id":"SC-2","title":"The stack runs as local processes and stops cleanly","covers":["REQ-1","REQ-2","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Start the stack with the native driver
# plan: {"id":"SC-2.1","kind":"cli","name":"Start the stack with the native driver","cli":{"command":"envstack","args":["up","--json","--driver","native","--instance","plan","--file","examples/envstack-native/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.driver.name","op":"equals","value":"native"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"files"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"files-init"},{"subject":"json","path":"$.dependencies[1].state","op":"equals","value":"completed"},{"subject":"json","path":"$.dependencies[1].exit_code","op":"equals","value":0},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--driver' \
		--arg 'native' \
		--arg '--instance' \
		--arg 'plan' \
		--arg '--file' \
		--arg 'examples/envstack-native/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.driver.name' equals '"native"'
	ps_expect json '.dependencies[0].name' equals '"files"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.dependencies[1].name' equals '"files-init"'
	ps_expect json '.dependencies[1].state' equals '"completed"'
	ps_expect json '.dependencies[1].exit_code' equals '0'
	ps_expect json '.services[0].state' equals '"healthy"'
}

# step: SC-2.2 Read the file the setup command wrote
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the file the setup command wrote","cli":{"command":"bash","args":["-c","set -o pipefail; curl -fsS \"$(envstack status --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -r '.dependencies[0].url')/hello.txt\""]},"expect":[{"subject":"stdout","op":"equals","value":"hello from setup\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; curl -fsS "$(envstack status --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -r '\''.dependencies[0].url'\'')/hello.txt"'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"hello from setup\n"'
}

# step: SC-2.3 Check status
# plan: {"id":"SC-2.3","kind":"cli","name":"Check status","cli":{"command":"envstack","args":["status","--json","--instance","plan","--file","examples/envstack-native/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.running","op":"equals","value":true},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"running"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--instance' \
		--arg 'plan' \
		--arg '--file' \
		--arg 'examples/envstack-native/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.running' equals 'true'
	ps_expect json '.dependencies[0].state' equals '"running"'
}

# step: SC-2.4 Read the file server's log
# plan: {"id":"SC-2.4","kind":"cli","name":"Read the file server's log","cli":{"command":"bash","args":["-c","set -o pipefail; envstack logs files --instance plan --file examples/envstack-native/stack/envstack.yaml | grep -c '^Serving HTTP on 127.0.0.1'"]},"expect":[{"subject":"stdout","op":"equals","value":"1\n"}]}
step_4() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack logs files --instance plan --file examples/envstack-native/stack/envstack.yaml | grep -c '\''^Serving HTTP on 127.0.0.1'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"1\n"'
}

# step: SC-2.5 Stop the stack and check nothing is left
# plan: {"id":"SC-2.5","kind":"cli","name":"Stop the stack and check nothing is left","cli":{"command":"bash","args":["-c","set -o pipefail; u=$(envstack status --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -r '.dependencies[0].url'); envstack down --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -c '[.stopped_dependencies, .kept_data]'; test ! -e examples/envstack-native/stack/.envstack/plan/data && echo data removed; curl -s -o /dev/null --max-time 2 \"$u\" || echo port free"]},"expect":[{"subject":"stdout","op":"equals","value":"[[\"files\"],false]\ndata removed\nport free\n"}]}
step_5() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; u=$(envstack status --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -r '\''.dependencies[0].url'\''); envstack down --json --instance plan --file examples/envstack-native/stack/envstack.yaml | jq -c '\''[.stopped_dependencies, .kept_data]'\''; test ! -e examples/envstack-native/stack/.envstack/plan/data && echo data removed; curl -s -o /dev/null --max-time 2 "$u" || echo port free'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"[[\"files\"],false]\ndata removed\nport free\n"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1

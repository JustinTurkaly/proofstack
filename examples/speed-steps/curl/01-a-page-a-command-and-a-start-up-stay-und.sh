#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A page, a command and a start-up stay under their limits
# plan: {"id":"SC-1","title":"A page, a command and a start-up stay under their limits","covers":["REQ-1","REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 The quick page answers fast, five at a time
# plan: {"id":"SC-1.1","kind":"speed","name":"The quick page answers fast, five at a time","speed":{"request":{"method":"GET","url":"{{base_url}}/quick"},"samples":100,"warmup":10,"concurrency":5},"expect":[{"subject":"p95","op":"at_most","value":100},{"subject":"p99","op":"at_most","value":250},{"subject":"per_second","op":"at_least","value":50}]}
step_1() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.2 A command finishes fast
# plan: {"id":"SC-1.2","kind":"speed","name":"A command finishes fast","speed":{"command":{"command":"true"}},"expect":[{"subject":"p95","op":"at_most","value":250}]}
step_2() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.3 The server is ready soon after its launch
# plan: {"id":"SC-1.3","kind":"speed","name":"The server is ready soon after its launch","speed":{"start":{"command":"speedserver","args":["-addr","127.0.0.1:8130","-boot","100ms"],"ready_url":"http://127.0.0.1:8130/quick"},"samples":3},"expect":[{"subject":"p50","op":"at_least","value":100},{"subject":"max","op":"at_most","value":2000}]}
step_3() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.4 The same, by what it prints
# plan: {"id":"SC-1.4","kind":"speed","name":"The same, by what it prints","speed":{"start":{"command":"speedserver","args":["-addr","127.0.0.1:8130","-boot","100ms"],"ready_output":"ready on"},"samples":3},"expect":[{"subject":"p50","op":"at_least","value":100},{"subject":"max","op":"at_most","value":2000}]}
step_4() {
	echo "a speed step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

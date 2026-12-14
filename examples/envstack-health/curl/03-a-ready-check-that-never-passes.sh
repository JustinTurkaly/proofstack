#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A ready check that never passes
# plan: {"id":"SC-3","title":"A ready check that never passes","covers":["REQ-2","REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Start a stack whose api never says it is ready
# plan: {"id":"SC-3.1","kind":"cli","name":"Start a stack whose api never says it is ready","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/never.yaml","--instance","never"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.services[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.services[0].check","op":"ends_with","value":"/status"},{"subject":"json","path":"$.services[0].expected","op":"equals","value":"200 with a body containing \"ready\""},{"subject":"json","path":"$.services[0].actual","op":"equals","value":"200 with a body without \"ready\""},{"subject":"json","path":"$.services[0].fix","op":"exists"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"not_started"},{"subject":"json","path":"$.services[1].blocked_by","op":"equals","value":"api"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/never.yaml' \
		--arg '--instance' \
		--arg 'never'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.services[0].state' equals '"failed"'
	ps_expect json '.services[0].check' ends_with '"/status"'
	ps_expect json '.services[0].expected' equals '"200 with a body containing \"ready\""'
	ps_expect json '.services[0].actual' equals '"200 with a body without \"ready\""'
	ps_expect json '.services[0].fix' exists
	ps_expect json '.services[1].state' equals '"not_started"'
	ps_expect json '.services[1].blocked_by' equals '"api"'
}

# step: SC-3.2 Stop instance never
# plan: {"id":"SC-3.2","kind":"cli","name":"Stop instance never","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/never.yaml","--instance","never"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/never.yaml' \
		--arg '--instance' \
		--arg 'never'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

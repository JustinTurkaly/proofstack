#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A surface that fails on purpose
# plan: {"id":"SC-2","title":"A surface that fails on purpose","covers":["REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Start a stack whose api answers 500 on /status
# plan: {"id":"SC-2.1","kind":"cli","name":"Start a stack whose api answers 500 on /status","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/broken.yaml","--instance","broken"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.surfaces[0].checks[0].check","op":"equals","value":"GET /status"},{"subject":"json","path":"$.surfaces[0].checks[0].state","op":"equals","value":"failed"},{"subject":"json","path":"$.surfaces[0].checks[0].expected","op":"equals","value":200},{"subject":"json","path":"$.surfaces[0].checks[0].actual","op":"equals","value":500},{"subject":"json","path":"$.surfaces[0].checks[1].state","op":"equals","value":"failed"},{"subject":"json","path":"$.surfaces[0].checks[1].actual","op":"starts_with","value":"exit "},{"subject":"json","path":"$.surfaces[0].fix","op":"contains","value":"GET /status"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/broken.yaml' \
		--arg '--instance' \
		--arg 'broken'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.surfaces[0].state' equals '"failed"'
	ps_expect json '.surfaces[0].checks[0].check' equals '"GET /status"'
	ps_expect json '.surfaces[0].checks[0].state' equals '"failed"'
	ps_expect json '.surfaces[0].checks[0].expected' equals '200'
	ps_expect json '.surfaces[0].checks[0].actual' equals '500'
	ps_expect json '.surfaces[0].checks[1].state' equals '"failed"'
	ps_expect json '.surfaces[0].checks[1].actual' starts_with '"exit "'
	ps_expect json '.surfaces[0].fix' contains '"GET /status"'
}

# step: SC-2.2 Stop instance broken
# plan: {"id":"SC-2.2","kind":"cli","name":"Stop instance broken","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/broken.yaml","--instance","broken"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/broken.yaml' \
		--arg '--instance' \
		--arg 'broken'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

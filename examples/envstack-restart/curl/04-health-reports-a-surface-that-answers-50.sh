#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Health reports a surface that answers 500
# plan: {"id":"SC-4","title":"Health reports a surface that answers 500","covers":["REQ-1","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Start the stack whose api answers 500 as instance fivehundred
# plan: {"id":"SC-4.1","kind":"cli","name":"Start the stack whose api answers 500 as instance fivehundred","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/broken.yaml","--instance","fivehundred"]},"expect":[{"subject":"exit_code","op":"equals","value":1}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/broken.yaml' \
		--arg '--instance' \
		--arg 'fivehundred'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
}

# step: SC-4.2 Check it again with health
# plan: {"id":"SC-4.2","kind":"cli","name":"Check it again with health","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-health/stack/broken.yaml","--instance","fivehundred"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.healthy","op":"equals","value":false},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].checks[0].expected","op":"equals","value":200},{"subject":"json","path":"$.surfaces[0].checks[0].actual","op":"equals","value":500}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/broken.yaml' \
		--arg '--instance' \
		--arg 'fivehundred'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.healthy' equals 'false'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.surfaces[0].checks[0].expected' equals '200'
	ps_expect json '.surfaces[0].checks[0].actual' equals '500'
}

# step: SC-4.3 Stop instance fivehundred
# plan: {"id":"SC-4.3","kind":"cli","name":"Stop instance fivehundred","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/broken.yaml","--instance","fivehundred"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/broken.yaml' \
		--arg '--instance' \
		--arg 'fivehundred'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1

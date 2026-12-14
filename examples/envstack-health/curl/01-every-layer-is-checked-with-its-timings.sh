#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Every layer is checked, with its timings
# plan: {"id":"SC-1","title":"Every layer is checked, with its timings","covers":["REQ-1","REQ-2","REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the probe stack as instance proof
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the probe stack as instance proof","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.services[0].name","op":"equals","value":"api"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].ready_ms","op":"at_least","value":900},{"subject":"json","path":"$.services[1].name","op":"equals","value":"worker"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].checks[0].check","op":"equals","value":"GET /status"},{"subject":"json","path":"$.surfaces[0].checks[0].state","op":"equals","value":"passed"},{"subject":"json","path":"$.surfaces[0].checks[0].actual","op":"equals","value":200},{"subject":"json","path":"$.surfaces[0].checks[1].check","op":"equals","value":"hurl checks/api.hurl"},{"subject":"json","path":"$.surfaces[0].checks[1].state","op":"equals","value":"passed"},{"subject":"json","path":"$.timings.dependencies_ms","op":"equals","value":0},{"subject":"json","path":"$.timings.services_ms","op":"at_least","value":900},{"subject":"json","path":"$.timings.surfaces_ms","op":"exists"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.services[0].name' equals '"api"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[0].ready_ms' at_least '900'
	ps_expect json '.services[1].name' equals '"worker"'
	ps_expect json '.services[1].state' equals '"healthy"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
	ps_expect json '.surfaces[0].checks[0].check' equals '"GET /status"'
	ps_expect json '.surfaces[0].checks[0].state' equals '"passed"'
	ps_expect json '.surfaces[0].checks[0].actual' equals '200'
	ps_expect json '.surfaces[0].checks[1].check' equals '"hurl checks/api.hurl"'
	ps_expect json '.surfaces[0].checks[1].state' equals '"passed"'
	ps_expect json '.timings.dependencies_ms' equals '0'
	ps_expect json '.timings.services_ms' at_least '900'
	ps_expect json '.timings.surfaces_ms' exists
}

# step: SC-1.2 Stop instance proof
# plan: {"id":"SC-1.2","kind":"cli","name":"Stop instance proof","cli":{"command":"envstack","args":["down","--file","examples/envstack-health/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

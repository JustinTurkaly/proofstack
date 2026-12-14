#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Up starts the hello stack and every surface passes
# plan: {"id":"SC-1","title":"Up starts the hello stack and every surface passes","covers":["REQ-1","REQ-3","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the hello stack as instance proof
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the hello stack as instance proof","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.docker.version","op":"exists"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"redis"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"seed"},{"subject":"json","path":"$.dependencies[1].state","op":"equals","value":"completed"},{"subject":"json","path":"$.dependencies[1].exit_code","op":"equals","value":0},{"subject":"json","path":"$.services[0].name","op":"equals","value":"hello"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].checks[1].check","op":"equals","value":"GET /greeting"},{"subject":"json","path":"$.surfaces[0].checks[1].state","op":"equals","value":"passed"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.docker.version' exists
	ps_expect json '.dependencies[0].name' equals '"redis"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.dependencies[1].name' equals '"seed"'
	ps_expect json '.dependencies[1].state' equals '"completed"'
	ps_expect json '.dependencies[1].exit_code' equals '0'
	ps_expect json '.services[0].name' equals '"hello"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
	ps_expect json '.surfaces[0].checks[1].check' equals '"GET /greeting"'
	ps_expect json '.surfaces[0].checks[1].state' equals '"passed"'
}

# step: SC-1.2 Read the greeting from the base_url in vars.env
# plan: {"id":"SC-1.2","kind":"cli","name":"Read the greeting from the base_url in vars.env","cli":{"command":"bash","args":["-c","set -e; . examples/envstack-up/stack/.envstack/proof/vars.env; curl -sS \"$base_url/greeting\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"hello from redis"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -e; . examples/envstack-up/stack/.envstack/proof/vars.env; curl -sS "$base_url/greeting"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"hello from redis"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

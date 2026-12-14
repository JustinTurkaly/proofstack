#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Mocks and stubs stand in for the api's neighbours
# plan: {"id":"SC-1","title":"Mocks and stubs stand in for the api's neighbours","covers":["REQ-1","REQ-2","REQ-3","REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the api-only profile as instance modes
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the api-only profile as instance modes","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","modes","--profile","api-only"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.environment","op":"equals","value":"profile api-only"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].mode","op":"equals","value":"stub"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"stubbed"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.dependencies[1].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.dependencies[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.dependencies[1].url","op":"starts_with","value":"http://127.0.0.1:"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"audit"},{"subject":"json","path":"$.services[0].mode","op":"equals","value":"stub"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].url","op":"starts_with","value":"tcp://127.0.0.1:"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"billing"},{"subject":"json","path":"$.services[1].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[1].url","op":"starts_with","value":"http://127.0.0.1:"},{"subject":"json","path":"$.services[2].name","op":"equals","value":"api"},{"subject":"json","path":"$.services[2].mode","op":"equals","value":"real"},{"subject":"json","path":"$.services[2].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].name","op":"equals","value":"api"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'modes' \
		--arg '--profile' \
		--arg 'api-only'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.environment' equals '"profile api-only"'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].mode' equals '"stub"'
	ps_expect json '.dependencies[0].state' equals '"stubbed"'
	ps_expect json '.dependencies[1].name' equals '"platforms"'
	ps_expect json '.dependencies[1].mode' equals '"mock"'
	ps_expect json '.dependencies[1].state' equals '"healthy"'
	ps_expect json '.dependencies[1].url' starts_with '"http://127.0.0.1:"'
	ps_expect json '.services[0].name' equals '"audit"'
	ps_expect json '.services[0].mode' equals '"stub"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[0].url' starts_with '"tcp://127.0.0.1:"'
	ps_expect json '.services[1].name' equals '"billing"'
	ps_expect json '.services[1].mode' equals '"mock"'
	ps_expect json '.services[1].state' equals '"healthy"'
	ps_expect json '.services[1].url' starts_with '"http://127.0.0.1:"'
	ps_expect json '.services[2].name' equals '"api"'
	ps_expect json '.services[2].mode' equals '"real"'
	ps_expect json '.services[2].state' equals '"healthy"'
	ps_expect json '.surfaces[0].name' equals '"api"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
}

# step: SC-1.2 Ask the api for its status
# plan: {"id":"SC-1.2","kind":"cli","name":"Ask the api for its status","cli":{"command":"envstack","args":["exec","--file","examples/envstack-modes/stack/envstack.yaml","--instance","modes","--","sh","-c","curl -fsS \"$PROOFSTACK_VAR_api_url/status\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"platforms ok, billing ok, cache off"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'exec' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'modes' \
		--arg '--' \
		--arg 'sh' \
		--arg '-c' \
		--arg 'curl -fsS "$PROOFSTACK_VAR_api_url/status"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"platforms ok, billing ok, cache off"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

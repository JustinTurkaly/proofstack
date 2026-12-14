#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Switching an instance from one profile to another
# plan: {"id":"SC-3","title":"Switching an instance from one profile to another","covers":["REQ-1","REQ-6","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Start the api-only profile as instance switch
# plan: {"id":"SC-3.1","kind":"cli","name":"Start the api-only profile as instance switch","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","switch","--profile","api-only"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"stubbed"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"billing"},{"subject":"json","path":"$.services[1].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'switch' \
		--arg '--profile' \
		--arg 'api-only'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].state' equals '"stubbed"'
	ps_expect json '.services[1].name' equals '"billing"'
	ps_expect json '.services[1].mode' equals '"mock"'
	ps_expect json '.services[1].state' equals '"healthy"'
}

# step: SC-3.2 Start the full profile on the same instance
# plan: {"id":"SC-3.2","kind":"cli","name":"Start the full profile on the same instance","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","switch","--profile","full"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.environment","op":"equals","value":"profile full"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].mode","op":"equals","value":"real"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"billing"},{"subject":"json","path":"$.services[1].mode","op":"equals","value":"real"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[3].name","op":"equals","value":"web"},{"subject":"json","path":"$.services[3].state","op":"equals","value":"healthy"},{"subject":"stderr","op":"contains","value":"stopped envstack-mock-billing: not needed by profile full"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'switch' \
		--arg '--profile' \
		--arg 'full'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.environment' equals '"profile full"'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].mode' equals '"real"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.services[1].name' equals '"billing"'
	ps_expect json '.services[1].mode' equals '"real"'
	ps_expect json '.services[1].state' equals '"healthy"'
	ps_expect json '.services[3].name' equals '"web"'
	ps_expect json '.services[3].state' equals '"healthy"'
	ps_expect stderr '' contains '"stopped envstack-mock-billing: not needed by profile full"'
}

# step: SC-3.3 List what instance switch runs
# plan: {"id":"SC-3.3","kind":"cli","name":"List what instance switch runs","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","switch"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.dependencies","op":"count","value":2},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.dependencies[1].mode","op":"equals","value":"mock"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'switch'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.dependencies' count '2'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[1].name' equals '"platforms"'
	ps_expect json '.dependencies[1].mode' equals '"mock"'
}

# step: SC-3.4 Check instance switch again
# plan: {"id":"SC-3.4","kind":"cli","name":"Check instance switch again","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","switch"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.environment","op":"equals","value":"profile full"},{"subject":"json","path":"$.services[1].mode","op":"equals","value":"real"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'switch'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.environment' equals '"profile full"'
	ps_expect json '.services[1].mode' equals '"real"'
}

# step: SC-3.5 Stop instance switch
# plan: {"id":"SC-3.5","kind":"cli","name":"Stop instance switch","cli":{"command":"envstack","args":["down","--file","examples/envstack-modes/stack/envstack.yaml","--instance","switch"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'switch'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1
ps_run step_4 'SC-3.4' 0 0 || exit 1
ps_run step_5 'SC-3.5' 0 0 || exit 1

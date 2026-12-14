#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Plan shows the environment and why, starting nothing
# plan: {"id":"SC-2","title":"Plan shows the environment and why, starting nothing","covers":["REQ-1","REQ-2","REQ-3","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Plan the api-only profile
# plan: {"id":"SC-2.1","kind":"cli","name":"Plan the api-only profile","cli":{"command":"envstack","args":["plan","--json","--file","examples/envstack-modes/stack/envstack.yaml","--profile","api-only"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.source","op":"equals","value":"profile api-only"},{"subject":"json","path":"$.under_test[0]","op":"equals","value":"api"},{"subject":"json","path":"$.parts[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.parts[0].kind","op":"equals","value":"dependency"},{"subject":"json","path":"$.parts[0].mode","op":"equals","value":"stub"},{"subject":"json","path":"$.parts[0].reason","op":"equals","value":"needed by api, stub by profile api-only"},{"subject":"json","path":"$.parts[2].name","op":"equals","value":"api"},{"subject":"json","path":"$.parts[2].reason","op":"equals","value":"under test"},{"subject":"json","path":"$.parts[4].name","op":"equals","value":"billing"},{"subject":"json","path":"$.parts[4].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.not_needed[0]","op":"equals","value":"web"},{"subject":"json","path":"$.surfaces[0]","op":"equals","value":"api"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'plan' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--profile' \
		--arg 'api-only'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.source' equals '"profile api-only"'
	ps_expect json '.under_test[0]' equals '"api"'
	ps_expect json '.parts[0].name' equals '"cache"'
	ps_expect json '.parts[0].kind' equals '"dependency"'
	ps_expect json '.parts[0].mode' equals '"stub"'
	ps_expect json '.parts[0].reason' equals '"needed by api, stub by profile api-only"'
	ps_expect json '.parts[2].name' equals '"api"'
	ps_expect json '.parts[2].reason' equals '"under test"'
	ps_expect json '.parts[4].name' equals '"billing"'
	ps_expect json '.parts[4].mode' equals '"mock"'
	ps_expect json '.not_needed[0]' equals '"web"'
	ps_expect json '.surfaces[0]' equals '"api"'
}

# step: SC-2.2 Plan a requires block that names only the api
# plan: {"id":"SC-2.2","kind":"cli","name":"Plan a requires block that names only the api","cli":{"command":"envstack","args":["plan","--json","--file","examples/envstack-modes/stack/envstack.yaml","--requires","examples/envstack-modes/stack/requires-api.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.source","op":"equals","value":"requires examples/envstack-modes/stack/requires-api.yaml"},{"subject":"json","path":"$.parts[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.parts[0].mode","op":"equals","value":"real"},{"subject":"json","path":"$.parts[0].reason","op":"equals","value":"needed by api"},{"subject":"json","path":"$.parts[1].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.parts[1].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.parts[1].reason","op":"equals","value":"needed by api, mock: it has no real mode"},{"subject":"json","path":"$.parts[3].name","op":"equals","value":"audit"},{"subject":"json","path":"$.parts[3].mode","op":"equals","value":"real"},{"subject":"json","path":"$.parts[4].name","op":"equals","value":"billing"},{"subject":"json","path":"$.parts[4].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.parts[4].reason","op":"equals","value":"needed by api, mock: services not under test run as their mock"},{"subject":"json","path":"$.not_needed[0]","op":"equals","value":"web"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'plan' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--requires' \
		--arg 'examples/envstack-modes/stack/requires-api.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.source' equals '"requires examples/envstack-modes/stack/requires-api.yaml"'
	ps_expect json '.parts[0].name' equals '"cache"'
	ps_expect json '.parts[0].mode' equals '"real"'
	ps_expect json '.parts[0].reason' equals '"needed by api"'
	ps_expect json '.parts[1].name' equals '"platforms"'
	ps_expect json '.parts[1].mode' equals '"mock"'
	ps_expect json '.parts[1].reason' equals '"needed by api, mock: it has no real mode"'
	ps_expect json '.parts[3].name' equals '"audit"'
	ps_expect json '.parts[3].mode' equals '"real"'
	ps_expect json '.parts[4].name' equals '"billing"'
	ps_expect json '.parts[4].mode' equals '"mock"'
	ps_expect json '.parts[4].reason' equals '"needed by api, mock: services not under test run as their mock"'
	ps_expect json '.not_needed[0]' equals '"web"'
}

# step: SC-2.3 Check that plan started nothing
# plan: {"id":"SC-2.3","kind":"cli","name":"Check that plan started nothing","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","plan"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.running","op":"equals","value":false}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'plan'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.running' equals 'false'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

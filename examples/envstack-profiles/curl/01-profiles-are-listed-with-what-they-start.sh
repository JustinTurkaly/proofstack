#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Profiles are listed with what they start
# plan: {"id":"SC-1","title":"Profiles are listed with what they start","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 List the modes stack's profiles
# plan: {"id":"SC-1.1","kind":"cli","name":"List the modes stack's profiles","cli":{"command":"envstack","args":["profiles","--json","--file","examples/envstack-modes/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stack","op":"equals","value":"modes"},{"subject":"json","path":"$.profiles[0].name","op":"equals","value":"api-only"},{"subject":"json","path":"$.profiles[0].parts[3].name","op":"equals","value":"audit"},{"subject":"json","path":"$.profiles[0].parts[3].mode","op":"equals","value":"stub"},{"subject":"json","path":"$.profiles[1].name","op":"equals","value":"full"},{"subject":"json","path":"$.profiles[1].parts[1].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.profiles[1].parts[1].mode","op":"equals","value":"mock"},{"subject":"json","path":"$.profiles[1].parts[4].name","op":"equals","value":"billing"},{"subject":"json","path":"$.profiles[1].parts[4].mode","op":"equals","value":"real"},{"subject":"json","path":"$.profiles[1].parts[5].name","op":"equals","value":"web"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'profiles' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stack' equals '"modes"'
	ps_expect json '.profiles[0].name' equals '"api-only"'
	ps_expect json '.profiles[0].parts[3].name' equals '"audit"'
	ps_expect json '.profiles[0].parts[3].mode' equals '"stub"'
	ps_expect json '.profiles[1].name' equals '"full"'
	ps_expect json '.profiles[1].parts[1].name' equals '"platforms"'
	ps_expect json '.profiles[1].parts[1].mode' equals '"mock"'
	ps_expect json '.profiles[1].parts[4].name' equals '"billing"'
	ps_expect json '.profiles[1].parts[4].mode' equals '"real"'
	ps_expect json '.profiles[1].parts[5].name' equals '"web"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

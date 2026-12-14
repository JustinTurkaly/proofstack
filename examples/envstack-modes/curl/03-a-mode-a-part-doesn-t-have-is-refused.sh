#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A mode a part doesn't have is refused
# plan: {"id":"SC-3","title":"A mode a part doesn't have is refused","covers":["REQ-1","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Plan with a requires block that asks for audit as a mock
# plan: {"id":"SC-3.1","kind":"cli","name":"Plan with a requires block that asks for audit as a mock","cli":{"command":"envstack","args":["plan","--json","--file","examples/envstack-modes/stack/envstack.yaml","--requires","examples/envstack-modes/stack/bad-requires.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"asks for audit as mock, and audit supports real and stub"},{"subject":"json","path":"$.error.fix","op":"contains","value":"add mock: { wiremock: DIR } to audit"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'plan' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--requires' \
		--arg 'examples/envstack-modes/stack/bad-requires.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"asks for audit as mock, and audit supports real and stub"'
	ps_expect json '.error.fix' contains '"add mock: { wiremock: DIR } to audit"'
}

# step: SC-3.2 Start with the same requires block
# plan: {"id":"SC-3.2","kind":"cli","name":"Start with the same requires block","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","refused","--requires","examples/envstack-modes/stack/bad-requires.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"audit supports real and stub"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'refused' \
		--arg '--requires' \
		--arg 'examples/envstack-modes/stack/bad-requires.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"audit supports real and stub"'
}

# step: SC-3.3 Check that nothing started
# plan: {"id":"SC-3.3","kind":"cli","name":"Check that nothing started","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","refused"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.running","op":"equals","value":false}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'refused'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.running' equals 'false'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

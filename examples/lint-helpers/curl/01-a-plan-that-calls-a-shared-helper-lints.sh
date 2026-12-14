#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A plan that calls a shared helper lints clean
# plan: {"id":"SC-1","title":"A plan that calls a shared helper lints clean","covers":["REQ-1","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Lint the fixture plan
# plan: {"id":"SC-1.1","kind":"cli","name":"Lint the fixture plan","cli":{"command":"proofstack","args":["--json","lint","examples/lint-helpers/fixture"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.errors","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"caps-gap","not":true}]}
step_1() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'lint' \
		--arg 'examples/lint-helpers/fixture'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.errors' equals '0'
	ps_expect --not stdout '' contains '"caps-gap"'
}

# step: SC-1.2 Read the fixture plan back
# plan: {"id":"SC-1.2","kind":"cli","name":"Read the fixture plan back","cli":{"command":"proofstack","args":["read","examples/lint-helpers/fixture"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.scenarios[1].steps[0].kind","op":"equals","value":"native"},{"subject":"json","path":"$.scenarios[1].steps[0].native.format","op":"equals","value":"playwright"},{"subject":"json","path":"$.scenarios[1].steps[0].native.code","op":"contains","value":"openForm(page)"}]}
step_2() {
	ps_cli 'proofstack' \
		--arg 'read' \
		--arg 'examples/lint-helpers/fixture'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.scenarios[1].steps[0].kind' equals '"native"'
	ps_expect json '.scenarios[1].steps[0].native.format' equals '"playwright"'
	ps_expect json '.scenarios[1].steps[0].native.code' contains '"openForm(page)"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Setup runs first, and the scenario reads what it saved
# plan: {"id":"SC-2","title":"Setup runs first, and the scenario reads what it saved","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.fixture.emit Write the workspace fixture's tests as curl scripts
# plan: {"id":"SC-2.fixture.emit","kind":"cli","name":"Write the workspace fixture's tests as curl scripts","cli":{"command":"sh","args":["-c","out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf \"$out\" && proofstack --json emit --to curl -o \"$out\" examples/setup-blocks/fixtures/workspace.json | jq -c \"{gaps}\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.gaps","op":"equals","value":[]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf "$out" && proofstack --json emit --to curl -o "$out" examples/setup-blocks/fixtures/workspace.json | jq -c "{gaps}"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.gaps' equals '[]'
}

# step: SC-2.1 Run the workspace tests
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the workspace tests","cli":{"command":"examples/setup-blocks/check.sh","args":["captures"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"setup-blocks captures: ok"}]}
step_2() {
	ps_cli 'examples/setup-blocks/check.sh' \
		--arg 'captures'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"setup-blocks captures: ok"'
}

ps_run step_1 'SC-2.fixture.emit' 0 0 || exit 1
ps_run step_2 'SC-2.1' 0 0 || exit 1

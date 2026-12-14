#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Two scenarios share a block, and the files run alone
# plan: {"id":"SC-1","title":"Two scenarios share a block, and the files run alone","covers":["REQ-1","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.fixture.emit Write the workspace fixture's tests as curl scripts
# plan: {"id":"SC-1.fixture.emit","kind":"cli","name":"Write the workspace fixture's tests as curl scripts","cli":{"command":"sh","args":["-c","out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf \"$out\" && proofstack --json emit --to curl -o \"$out\" examples/setup-blocks/fixtures/workspace.json | jq -c \"{gaps}\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.gaps","op":"equals","value":[]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf "$out" && proofstack --json emit --to curl -o "$out" examples/setup-blocks/fixtures/workspace.json | jq -c "{gaps}"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.gaps' equals '[]'
}

# step: SC-1.1 Run each emitted script with bash alone
# plan: {"id":"SC-1.1","kind":"cli","name":"Run each emitted script with bash alone","cli":{"command":"examples/setup-blocks/check.sh","args":["alone"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"setup-blocks alone: ok"}]}
step_2() {
	ps_cli 'examples/setup-blocks/check.sh' \
		--arg 'alone'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"setup-blocks alone: ok"'
}

ps_run step_1 'SC-1.fixture.emit' 0 0 || exit 1
ps_run step_2 'SC-1.1' 0 0 || exit 1

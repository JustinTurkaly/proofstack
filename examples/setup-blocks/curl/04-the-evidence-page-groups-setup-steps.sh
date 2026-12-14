#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page groups setup steps
# plan: {"id":"SC-4","title":"The evidence page groups setup steps","covers":["REQ-6","REQ-7","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.fixture.emit Write the workspace fixture's tests as curl scripts
# plan: {"id":"SC-4.fixture.emit","kind":"cli","name":"Write the workspace fixture's tests as curl scripts","cli":{"command":"sh","args":["-c","out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf \"$out\" && proofstack --json emit --to curl -o \"$out\" examples/setup-blocks/fixtures/workspace.json | jq -c \"{gaps}\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.gaps","op":"equals","value":[]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/workspace; rm -rf "$out" && proofstack --json emit --to curl -o "$out" examples/setup-blocks/fixtures/workspace.json | jq -c "{gaps}"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.gaps' equals '[]'
}

# step: SC-4.fixture-2.emit Write the broken-setup fixture's tests as curl scripts
# plan: {"id":"SC-4.fixture-2.emit","kind":"cli","name":"Write the broken-setup fixture's tests as curl scripts","cli":{"command":"sh","args":["-c","out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/broken-setup; rm -rf \"$out\" && proofstack --json emit --to curl -o \"$out\" examples/setup-blocks/fixtures/broken-setup.json | jq -c \"{gaps}\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.gaps","op":"equals","value":[]}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'out=${PROOFSTACK_SETUP_BLOCKS_OUT:-/tmp/proofstack-setup-blocks}/broken-setup; rm -rf "$out" && proofstack --json emit --to curl -o "$out" examples/setup-blocks/fixtures/broken-setup.json | jq -c "{gaps}"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.gaps' equals '[]'
}

# step: SC-4.1 Render pages for a passing and a failing setup
# plan: {"id":"SC-4.1","kind":"cli","name":"Render pages for a passing and a failing setup","cli":{"command":"examples/setup-blocks/check.sh","args":["evidence"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"setup-blocks evidence: ok"}]}
step_3() {
	ps_cli 'examples/setup-blocks/check.sh' \
		--arg 'evidence'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"setup-blocks evidence: ok"'
}

ps_run step_1 'SC-4.fixture.emit' 0 0 || exit 1
ps_run step_2 'SC-4.fixture-2.emit' 0 0 || exit 1
ps_run step_3 'SC-4.1' 0 0 || exit 1

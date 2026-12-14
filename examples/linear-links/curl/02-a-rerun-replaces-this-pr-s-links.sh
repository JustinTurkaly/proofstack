#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A rerun replaces this PR's links
# plan: {"id":"SC-2","title":"A rerun replaces this PR's links","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Publish again on the same PR
# plan: {"id":"SC-2.1","kind":"cli","name":"Publish again on the same PR","cli":{"command":"tools/linear-links/test.sh","args":["rerun"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"linear-links rerun: ok"}]}
step_1() {
	ps_cli 'tools/linear-links/test.sh' \
		--arg 'rerun'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"linear-links rerun: ok"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

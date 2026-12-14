#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The PR's own ticket gets its plan and evidence links
# plan: {"id":"SC-1","title":"The PR's own ticket gets its plan and evidence links","covers":["REQ-1","REQ-2","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Publish for the PR's own ticket
# plan: {"id":"SC-1.1","kind":"cli","name":"Publish for the PR's own ticket","cli":{"command":"tools/linear-links/test.sh","args":["links"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"linear-links links: ok"}]}
step_1() {
	ps_cli 'tools/linear-links/test.sh' \
		--arg 'links'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"linear-links links: ok"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

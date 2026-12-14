#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 No key, no posting
# plan: {"id":"SC-4","title":"No key, no posting","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Publish with no key
# plan: {"id":"SC-4.1","kind":"cli","name":"Publish with no key","cli":{"command":"tools/linear-links/test.sh","args":["no-key"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"linear-links no-key: ok"}]}
step_1() {
	ps_cli 'tools/linear-links/test.sh' \
		--arg 'no-key'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"linear-links no-key: ok"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

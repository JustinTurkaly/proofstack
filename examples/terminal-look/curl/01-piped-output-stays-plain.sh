#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Piped output stays plain
# plan: {"id":"SC-1","title":"Piped output stays plain","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Read the example spec through a pipe
# plan: {"id":"SC-1.1","kind":"cli","name":"Read the example spec through a pipe","cli":{"command":"proofstack","args":["spec","read","examples/campaign-sync/spec.md"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"  REQ-1    event"},{"subject":"stdout","op":"contains","value":"\u001b","not":true}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'spec' \
		--arg 'read' \
		--arg 'examples/campaign-sync/spec.md'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"  REQ-1    event"'
	ps_expect --not stdout '' contains '"\u001b"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

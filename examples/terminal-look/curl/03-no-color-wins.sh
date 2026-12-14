#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 NO_COLOR wins
# plan: {"id":"SC-3","title":"NO_COLOR wins","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Read the example spec with NO_COLOR and FORCE_COLOR set
# plan: {"id":"SC-3.1","kind":"cli","name":"Read the example spec with NO_COLOR and FORCE_COLOR set","cli":{"command":"proofstack","args":["spec","read","examples/campaign-sync/spec.md"],"env":[{"name":"FORCE_COLOR","value":"1"},{"name":"NO_COLOR","value":"1"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"REQ-1"},{"subject":"stdout","op":"contains","value":"\u001b","not":true}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'spec' \
		--arg 'read' \
		--arg 'examples/campaign-sync/spec.md' \
		--env 'FORCE_COLOR=1' \
		--env 'NO_COLOR=1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"REQ-1"'
	ps_expect --not stdout '' contains '"\u001b"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

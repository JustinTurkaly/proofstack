#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 JSON never changes
# plan: {"id":"SC-4","title":"JSON never changes","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Read the example spec as JSON with FORCE_COLOR set
# plan: {"id":"SC-4.1","kind":"cli","name":"Read the example spec as JSON with FORCE_COLOR set","cli":{"command":"proofstack","args":["spec","read","--json","examples/campaign-sync/spec.md"],"env":[{"name":"FORCE_COLOR","value":"1"},{"name":"NO_COLOR","value":""}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.title","op":"equals","value":"Sync campaigns to a partner ad API"},{"subject":"stdout","op":"contains","value":"\u001b","not":true},{"subject":"stderr","op":"is_empty"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'spec' \
		--arg 'read' \
		--arg '--json' \
		--arg 'examples/campaign-sync/spec.md' \
		--env 'FORCE_COLOR=1' \
		--env 'NO_COLOR='
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.title' equals '"Sync campaigns to a partner ad API"'
	ps_expect --not stdout '' contains '"\u001b"'
	ps_expect stderr '' is_empty
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

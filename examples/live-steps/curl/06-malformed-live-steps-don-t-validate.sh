#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 Malformed live steps don't validate
# plan: {"id":"SC-6","title":"Malformed live steps don't validate","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Validate a plan with three mistakes
# plan: {"id":"SC-6.1","kind":"cli","name":"Validate a plan with three mistakes","cli":{"command":"sh","args":["-c","proofstack validate examples/live-steps/fixtures/bad.json 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"\"ana\" isn't connected here"},{"subject":"stdout","op":"contains","value":"which only a phoenix client does"},{"subject":"stdout","op":"contains","value":"would pass before a late message could arrive"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack validate examples/live-steps/fixtures/bad.json 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"\"ana\" isn'\''t connected here"'
	ps_expect stdout '' contains '"which only a phoenix client does"'
	ps_expect stdout '' contains '"would pass before a late message could arrive"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1

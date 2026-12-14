#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A kind the adapter doesn't claim still fails lint
# plan: {"id":"SC-2","title":"A kind the adapter doesn't claim still fails lint","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Lint a Hurl plan against Playwright
# plan: {"id":"SC-2.1","kind":"cli","name":"Lint a Hurl plan against Playwright","cli":{"command":"proofstack","args":["--json","lint","--to","playwright","examples/campaign-sync"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"stdout","op":"contains","value":"needs kind http"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'lint' \
		--arg '--to' \
		--arg 'playwright' \
		--arg 'examples/campaign-sync'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect stdout '' contains '"needs kind http"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

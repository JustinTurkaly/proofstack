#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page shows the checks and the wait
# plan: {"id":"SC-4","title":"The evidence page shows the checks and the wait","covers":["REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Open the evidence page for the orders run
# plan: {"id":"SC-4.1","kind":"cli","name":"Open the evidence page for the orders run","covers":["REQ-3","REQ-4"],"cli":{"command":"sh","args":["-c","grep -o -e 'Rows include a match' -e 'Rows where key = &#34;999&#34; are absent' -e 'waited [0-9.]*m*s' out/evidence-data-checks-checks.html | sort | uniq -c"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"Rows include a match"},{"subject":"stdout","op":"contains","value":"are absent"},{"subject":"stdout","op":"contains","value":"waited"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -o -e '\''Rows include a match'\'' -e '\''Rows where key = &#34;999&#34; are absent'\'' -e '\''waited [0-9.]*m*s'\'' out/evidence-data-checks-checks.html | sort | uniq -c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"Rows include a match"'
	ps_expect stdout '' contains '"are absent"'
	ps_expect stdout '' contains '"waited"'
}

# step: SC-4.2 Take the stack down
# plan: {"id":"SC-4.2","kind":"cli","name":"Take the stack down","covers":["REQ-3"],"cli":{"command":"envstack","args":["down","--file","examples/envstack-kitchen/stack/envstack.yaml","--instance","datachecks"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'datachecks'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

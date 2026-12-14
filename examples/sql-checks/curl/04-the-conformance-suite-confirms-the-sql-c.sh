#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The conformance suite confirms the sql claims
# plan: {"id":"SC-4","title":"The conformance suite confirms the sql claims","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run conformance for curl with a database
# plan: {"id":"SC-4.1","kind":"cli","name":"Run conformance for curl with a database","cli":{"command":"sh","args":["-c","PROOFSTACK_CONFORMANCE_DB=\"$PROOFSTACK_VAR_db\" proofstack conformance --json --format curl | jq -c '{format, sql: ([.confirmed[] | select(. == \"kind sql\" or . == \"subject row_count\" or . == \"subject row\" or . == \"subject column\" or . == \"capture row\")] | length), untested: ([.untested // [] | .[] | select(. != \"kind seed\")] | length)}' "]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.sql","op":"equals","value":5},{"subject":"json","path":"$.untested","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'PROOFSTACK_CONFORMANCE_DB="$PROOFSTACK_VAR_db" proofstack conformance --json --format curl | jq -c '\''{format, sql: ([.confirmed[] | select(. == "kind sql" or . == "subject row_count" or . == "subject row" or . == "subject column" or . == "capture row")] | length), untested: ([.untested // [] | .[] | select(. != "kind seed")] | length)}'\'' '
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.sql' equals '5'
	ps_expect json '.untested' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

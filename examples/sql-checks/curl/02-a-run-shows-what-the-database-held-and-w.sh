#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A run shows what the database held, and what it did not
# plan: {"id":"SC-2","title":"A run shows what the database held, and what it did not","covers":["REQ-2","REQ-4","REQ-6","REQ-8","REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the fixture: one check passes, one fails, one tries to write
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the fixture: one check passes, one fails, one tries to write","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && proofstack run -o \"$d/run.json\" --html \"$d/evidence.html\" examples/sql-checks/fixture >/dev/null 2>\"$d/err\"; code=$?; pw=$(printf '%s' \"$PROOFSTACK_VAR_db\" | sed -n 's#^[a-z]*://[^:/@]*:\\([^@]*\\)@.*#\\1#p'); leaks=$(cat \"$d/run.json\" \"$d/evidence.html\" \"$d/err\" | grep -cF -e \"$PROOFSTACK_VAR_db\" -e \"${pw:-$PROOFSTACK_VAR_db}\"); jq -c --argjson code \"$code\" --argjson leaks \"$leaks\" --argjson button \"$(grep -c 'data-proofstack=\"run-query\"' \"$d/evidence.html\")\" --argjson shown \"$(grep -c 'select id, body from proofstack_notes' \"$d/evidence.html\")\" '{code: $code, leaks: $leaks, button: $button, shown: ($shown > 0), statuses: [.scenarios[].steps[0].status], found: .scenarios[0].steps[0].query.rows, missing: .scenarios[1].steps[0].expects[0], readonly: .scenarios[2].steps[0].error}' \"$d/run.json\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.statuses","op":"equals","value":["passed","failed","errored"]},{"subject":"json","path":"$.found[0][1]","op":"equals","value":"hello from proofstack"},{"subject":"json","path":"$.missing.status","op":"equals","value":"failed"},{"subject":"json","path":"$.missing.actual","op":"equals","value":0},{"subject":"json","path":"$.readonly","op":"contains","value":"\"write\": true"},{"subject":"json","path":"$.shown","op":"equals","value":true},{"subject":"json","path":"$.button","op":"at_least","value":1},{"subject":"json","path":"$.leaks","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && proofstack run -o "$d/run.json" --html "$d/evidence.html" examples/sql-checks/fixture >/dev/null 2>"$d/err"; code=$?; pw=$(printf '\''%s'\'' "$PROOFSTACK_VAR_db" | sed -n '\''s#^[a-z]*://[^:/@]*:\([^@]*\)@.*#\1#p'\''); leaks=$(cat "$d/run.json" "$d/evidence.html" "$d/err" | grep -cF -e "$PROOFSTACK_VAR_db" -e "${pw:-$PROOFSTACK_VAR_db}"); jq -c --argjson code "$code" --argjson leaks "$leaks" --argjson button "$(grep -c '\''data-proofstack="run-query"'\'' "$d/evidence.html")" --argjson shown "$(grep -c '\''select id, body from proofstack_notes'\'' "$d/evidence.html")" '\''{code: $code, leaks: $leaks, button: $button, shown: ($shown > 0), statuses: [.scenarios[].steps[0].status], found: .scenarios[0].steps[0].query.rows, missing: .scenarios[1].steps[0].expects[0], readonly: .scenarios[2].steps[0].error}'\'' "$d/run.json"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.statuses' equals '["passed","failed","errored"]'
	ps_expect json '.found[0][1]' equals '"hello from proofstack"'
	ps_expect json '.missing.status' equals '"failed"'
	ps_expect json '.missing.actual' equals '0'
	ps_expect json '.readonly' contains '"\"write\": true"'
	ps_expect json '.shown' equals 'true'
	ps_expect json '.button' at_least '1'
	ps_expect json '.leaks' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

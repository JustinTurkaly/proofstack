#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Hurl and curl keep sql steps when they write and read a plan
# plan: {"id":"SC-3","title":"Hurl and curl keep sql steps when they write and read a plan","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Emit the fixture to Hurl and curl and read both back
# plan: {"id":"SC-3.1","kind":"cli","name":"Emit the fixture to Hurl and curl and read both back","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && for f in hurl curl; do proofstack emit --to $f -o \"$d/$f\" examples/sql-checks/fixture-ir/plan.json >/dev/null && proofstack --json read \"$d/$f\" | jq -S 'del(.. | .source?) | .scenarios' > \"$d/$f.json\" || exit 1; done && jq -S 'del(.. | .source?) | .scenarios' examples/sql-checks/fixture-ir/plan.json > \"$d/want.json\" && diff \"$d/want.json\" \"$d/hurl.json\" && diff \"$d/want.json\" \"$d/curl.json\" && grep -c '^# @sql$' \"$d/hurl/\"*.hurl | awk -F: '{n+=$2} END {print \"hurl sql blocks \" n}' "]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"hurl sql blocks 3"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && for f in hurl curl; do proofstack emit --to $f -o "$d/$f" examples/sql-checks/fixture-ir/plan.json >/dev/null && proofstack --json read "$d/$f" | jq -S '\''del(.. | .source?) | .scenarios'\'' > "$d/$f.json" || exit 1; done && jq -S '\''del(.. | .source?) | .scenarios'\'' examples/sql-checks/fixture-ir/plan.json > "$d/want.json" && diff "$d/want.json" "$d/hurl.json" && diff "$d/want.json" "$d/curl.json" && grep -c '\''^# @sql$'\'' "$d/hurl/"*.hurl | awk -F: '\''{n+=$2} END {print "hurl sql blocks " n}'\'' '
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"hurl sql blocks 3"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

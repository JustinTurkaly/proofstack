#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Every drafted factory makes a valid record without edits
# plan: {"id":"SC-2","title":"Every drafted factory makes a valid record without edits","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Make a record from each
# plan: {"id":"SC-2.1","kind":"cli","name":"Make a record from each","cli":{"command":"sh","args":["-c","n=0; m=0; for f in $(envstack data factories --json --file examples/envstack-infer/stack/envstack.yaml | jq -r '.factories[].name'); do m=$((m+1)); if envstack data make \"$f\" --file examples/envstack-infer/stack/envstack.yaml >/dev/null; then n=$((n+1)); else echo \"failed: $f\"; fi; done; echo \"made $n of $m\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"made 8 of 8"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'n=0; m=0; for f in $(envstack data factories --json --file examples/envstack-infer/stack/envstack.yaml | jq -r '\''.factories[].name'\''); do m=$((m+1)); if envstack data make "$f" --file examples/envstack-infer/stack/envstack.yaml >/dev/null; then n=$((n+1)); else echo "failed: $f"; fi; done; echo "made $n of $m"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"made 8 of 8"'
}

# step: SC-2.2 Count the records
# plan: {"id":"SC-2.2","kind":"cli","name":"Count the records","cli":{"command":"sh","args":["-c","docker compose -p infer-main exec -T db psql -U console -At -c \"select 'advertisers: ' || count(*) from advertisers; select 'campaigns: ' || count(*) from campaigns; select 'tokens: ' || count(*) from tokens; select 'users: ' || count(*) from users\" && envstack exec --file examples/envstack-infer/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/campaign-events/examinemessage?initialPosition=earliest&messagePosition=1\"' | jq -c '{has_budget: (.budget_cents | type)}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"campaigns: 3"},{"subject":"stdout","op":"contains","value":"tokens: 1"},{"subject":"stdout","op":"contains","value":"users: 2"},{"subject":"stdout","op":"contains","value":"{\"has_budget\":\"number\"}"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p infer-main exec -T db psql -U console -At -c "select '\''advertisers: '\'' || count(*) from advertisers; select '\''campaigns: '\'' || count(*) from campaigns; select '\''tokens: '\'' || count(*) from tokens; select '\''users: '\'' || count(*) from users" && envstack exec --file examples/envstack-infer/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/campaign-events/examinemessage?initialPosition=earliest&messagePosition=1"'\'' | jq -c '\''{has_budget: (.budget_cents | type)}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"campaigns: 3"'
	ps_expect stdout '' contains '"tokens: 1"'
	ps_expect stdout '' contains '"users: 2"'
	ps_expect stdout '' contains '"{\"has_budget\":\"number\"}"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

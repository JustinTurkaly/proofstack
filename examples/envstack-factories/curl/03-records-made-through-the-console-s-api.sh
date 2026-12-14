#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Records made through the console's API
# plan: {"id":"SC-3","title":"Records made through the console's API","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Make a campaign through the API
# plan: {"id":"SC-3.1","kind":"cli","name":"Make a campaign through the API","cli":{"command":"sh","args":["-c","id=$(envstack data make campaign_via_api --set 'advertiser_id=${acme.id}' --json --file examples/envstack-factories/stack/envstack.yaml | jq -r 'select(.written[0].store == \"console\") | .record.id') && test -n \"$id\" && docker compose -p ads-main exec -T db psql -U console -At -c \"select 'campaigns with that id: ' || count(*) from campaigns where id = '$id'\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"campaigns with that id: 1"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'id=$(envstack data make campaign_via_api --set '\''advertiser_id=${acme.id}'\'' --json --file examples/envstack-factories/stack/envstack.yaml | jq -r '\''select(.written[0].store == "console") | .record.id'\'') && test -n "$id" && docker compose -p ads-main exec -T db psql -U console -At -c "select '\''campaigns with that id: '\'' || count(*) from campaigns where id = '\''$id'\''"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"campaigns with that id: 1"'
}

# step: SC-3.2 A campaign the console refuses
# plan: {"id":"SC-3.2","kind":"cli","name":"A campaign the console refuses","cli":{"command":"envstack","args":["data","make","campaign_via_api","--set","name=ab","--set","advertiser_id=${acme.id}","--json","--file","examples/envstack-factories/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"factory campaign_via_api"},{"subject":"json","path":"$.error.message","op":"contains","value":"name must be at least 3 characters"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'make' \
		--arg 'campaign_via_api' \
		--arg '--set' \
		--arg 'name=ab' \
		--arg '--set' \
		--arg 'advertiser_id=${acme.id}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-factories/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"factory campaign_via_api"'
	ps_expect json '.error.message' contains '"name must be at least 3 characters"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

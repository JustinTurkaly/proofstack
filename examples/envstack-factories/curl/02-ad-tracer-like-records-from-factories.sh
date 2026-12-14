#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Ad Tracer-like records from factories
# plan: {"id":"SC-2","title":"Ad Tracer-like records from factories","covers":["REQ-2","REQ-4","REQ-5","REQ-6","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Make a synced campaign
# plan: {"id":"SC-2.1","kind":"cli","name":"Make a synced campaign","cli":{"command":"sh","args":["-c","envstack data make campaign:synced --seed 7 --json --file examples/envstack-factories/stack/envstack.yaml | jq '{record, stores: [.written[].store], ref_used: (.record.advertiser_id == .written[0].record.id), sync: [.written[] | select(.store == \"db.console.campaign_sync\") | .record.platform]}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stores","op":"count","value":5},{"subject":"json","path":"$.stores[0]","op":"equals","value":"db.console.advertisers"},{"subject":"json","path":"$.stores[4]","op":"equals","value":"bus.campaign-events"},{"subject":"json","path":"$.ref_used","op":"equals","value":true},{"subject":"json","path":"$.record.status","op":"equals","value":"active"},{"subject":"json","path":"$.record.version","op":"equals","value":1},{"subject":"json","path":"$.record.platforms[1]","op":"equals","value":"search"},{"subject":"json","path":"$.sync[0]","op":"equals","value":"social"},{"subject":"json","path":"$.sync[1]","op":"equals","value":"search"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data make campaign:synced --seed 7 --json --file examples/envstack-factories/stack/envstack.yaml | jq '\''{record, stores: [.written[].store], ref_used: (.record.advertiser_id == .written[0].record.id), sync: [.written[] | select(.store == "db.console.campaign_sync") | .record.platform]}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stores' count '5'
	ps_expect json '.stores[0]' equals '"db.console.advertisers"'
	ps_expect json '.stores[4]' equals '"bus.campaign-events"'
	ps_expect json '.ref_used' equals 'true'
	ps_expect json '.record.status' equals '"active"'
	ps_expect json '.record.version' equals '1'
	ps_expect json '.record.platforms[1]' equals '"search"'
	ps_expect json '.sync[0]' equals '"social"'
	ps_expect json '.sync[1]' equals '"search"'
}

# step: SC-2.2 Read the sync rows
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the sync rows","cli":{"command":"sh","args":["-c","docker compose -p ads-main exec -T db psql -U console -At -c 'select platform, status from campaign_sync order by platform'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"search|synced"},{"subject":"stdout","op":"contains","value":"social|synced"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p ads-main exec -T db psql -U console -At -c '\''select platform, status from campaign_sync order by platform'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"search|synced"'
	ps_expect stdout '' contains '"social|synced"'
}

# step: SC-2.3 Read the event
# plan: {"id":"SC-2.3","kind":"cli","name":"Read the event","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-factories/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/campaign-events/examinemessage?initialPosition=earliest&messagePosition=1\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.type","op":"equals","value":"campaign.synced"},{"subject":"json","path":"$.campaign_id","op":"exists"},{"subject":"json","path":"$.platforms","op":"count","value":2}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-factories/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/campaign-events/examinemessage?initialPosition=earliest&messagePosition=1"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.type' equals '"campaign.synced"'
	ps_expect json '.campaign_id' exists
	ps_expect json '.platforms' count '2'
}

# step: SC-2.4 Make advertiser acme
# plan: {"id":"SC-2.4","kind":"cli","name":"Make advertiser acme","cli":{"command":"envstack","args":["data","make","advertiser","west_coast","--set","name=Acme","--as","acme","--json","--file","examples/envstack-factories/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.name","op":"equals","value":"Acme"},{"subject":"json","path":"$.record.time_zone","op":"equals","value":"America/Los_Angeles"},{"subject":"json","path":"$.record.currency","op":"equals","value":"USD"},{"subject":"json","path":"$.as","op":"equals","value":"acme"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'make' \
		--arg 'advertiser' \
		--arg 'west_coast' \
		--arg '--set' \
		--arg 'name=Acme' \
		--arg '--as' \
		--arg 'acme' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-factories/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.name' equals '"Acme"'
	ps_expect json '.record.time_zone' equals '"America/Los_Angeles"'
	ps_expect json '.record.currency' equals '"USD"'
	ps_expect json '.as' equals '"acme"'
}

# step: SC-2.5 Make a campaign for acme
# plan: {"id":"SC-2.5","kind":"cli","name":"Make a campaign for acme","cli":{"command":"sh","args":["-c","envstack data make campaign paused synced --set 'advertiser_id=${acme.id}' --json --file examples/envstack-factories/stack/envstack.yaml | jq '{record, traits, stores: [.written[].store]}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stores[0]","op":"equals","value":"db.console.campaigns"},{"subject":"json","path":"$.stores","op":"count","value":4},{"subject":"json","path":"$.record.status","op":"equals","value":"paused"},{"subject":"json","path":"$.traits[1]","op":"equals","value":"synced"}]}
step_5() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data make campaign paused synced --set '\''advertiser_id=${acme.id}'\'' --json --file examples/envstack-factories/stack/envstack.yaml | jq '\''{record, traits, stores: [.written[].store]}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stores[0]' equals '"db.console.campaigns"'
	ps_expect json '.stores' count '4'
	ps_expect json '.record.status' equals '"paused"'
	ps_expect json '.traits[1]' equals '"synced"'
}

# step: SC-2.6 Count acme's campaigns
# plan: {"id":"SC-2.6","kind":"cli","name":"Count acme's campaigns","cli":{"command":"sh","args":["-c","docker compose -p ads-main exec -T db psql -U console -At -c \"select 'acme paused campaigns: ' || count(*) from campaigns c join advertisers a on a.id = c.advertiser_id where a.name = 'Acme' and c.status = 'paused'\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"acme paused campaigns: 1"}]}
step_6() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p ads-main exec -T db psql -U console -At -c "select '\''acme paused campaigns: '\'' || count(*) from campaigns c join advertisers a on a.id = c.advertiser_id where a.name = '\''Acme'\'' and c.status = '\''paused'\''"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"acme paused campaigns: 1"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1
ps_run step_6 'SC-2.6' 0 0 || exit 1

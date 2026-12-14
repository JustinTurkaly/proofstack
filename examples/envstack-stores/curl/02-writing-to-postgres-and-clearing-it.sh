#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Writing to Postgres and clearing it
# plan: {"id":"SC-2","title":"Writing to Postgres and clearing it","covers":["REQ-3","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Insert an advertiser
# plan: {"id":"SC-2.1","kind":"cli","name":"Insert an advertiser","cli":{"command":"envstack","args":["data","insert","db.ads.advertisers","{\"name\":\"Acme\"}","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.store","op":"equals","value":"db.ads.advertisers"},{"subject":"json","path":"$.record.name","op":"equals","value":"Acme"},{"subject":"json","path":"$.record.currency","op":"equals","value":"USD"},{"subject":"json","path":"$.record.id","op":"matches","value":"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'db.ads.advertisers' \
		--arg '{"name":"Acme"}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.store' equals '"db.ads.advertisers"'
	ps_expect json '.record.name' equals '"Acme"'
	ps_expect json '.record.currency' equals '"USD"'
	ps_expect json '.record.id' matches '"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"'
}

# step: SC-2.2 Insert a campaign
# plan: {"id":"SC-2.2","kind":"cli","name":"Insert a campaign","cli":{"command":"sh","args":["-c","id=$(envstack data insert db.ads.advertisers '{\"name\":\"Acme\"}' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns \"{\\\"advertiser_id\\\":\\\"$id\\\",\\\"name\\\":\\\"Spring\\\",\\\"tags\\\":[\\\"video\\\",\\\"retail\\\"],\\\"budget\\\":12.5}\" --json --file examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.id","op":"equals","value":1},{"subject":"json","path":"$.record.status","op":"equals","value":"draft"},{"subject":"json","path":"$.record.tags[1]","op":"equals","value":"retail"},{"subject":"json","path":"$.record.budget","op":"equals","value":12.5}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'id=$(envstack data insert db.ads.advertisers '\''{"name":"Acme"}'\'' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns "{\"advertiser_id\":\"$id\",\"name\":\"Spring\",\"tags\":[\"video\",\"retail\"],\"budget\":12.5}" --json --file examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.id' equals '1'
	ps_expect json '.record.status' equals '"draft"'
	ps_expect json '.record.tags[1]' equals '"retail"'
	ps_expect json '.record.budget' equals '12.5'
}

# step: SC-2.3 Insert a campaign with a bad reference
# plan: {"id":"SC-2.3","kind":"cli","name":"Insert a campaign with a bad reference","cli":{"command":"envstack","args":["data","insert","db.ads.campaigns","{\"advertiser_id\":\"00000000-0000-0000-0000-000000000000\",\"name\":\"Lost\"}","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"violates foreign key constraint"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack data schema db.ads.campaigns"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'db.ads.campaigns' \
		--arg '{"advertiser_id":"00000000-0000-0000-0000-000000000000","name":"Lost"}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"violates foreign key constraint"'
	ps_expect json '.error.fix' contains '"envstack data schema db.ads.campaigns"'
}

# step: SC-2.4 Insert a campaign with a bad status
# plan: {"id":"SC-2.4","kind":"cli","name":"Insert a campaign with a bad status","cli":{"command":"sh","args":["-c","id=$(envstack data insert db.ads.advertisers '{\"name\":\"Acme\"}' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns \"{\\\"advertiser_id\\\":\\\"$id\\\",\\\"name\\\":\\\"x\\\",\\\"status\\\":\\\"sold\\\"}\" --json --file examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"invalid input value for enum campaign_status"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'id=$(envstack data insert db.ads.advertisers '\''{"name":"Acme"}'\'' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns "{\"advertiser_id\":\"$id\",\"name\":\"x\",\"status\":\"sold\"}" --json --file examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"invalid input value for enum campaign_status"'
}

# step: SC-2.5 Insert a list of records
# plan: {"id":"SC-2.5","kind":"cli","name":"Insert a list of records","cli":{"command":"envstack","args":["data","insert","db.ads.advertisers","[{\"name\":\"Bolt\"},{\"name\":\"Cove\",\"currency\":\"EUR\"}]","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.records","op":"count","value":2},{"subject":"json","path":"$.records[1].currency","op":"equals","value":"EUR"}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'db.ads.advertisers' \
		--arg '[{"name":"Bolt"},{"name":"Cove","currency":"EUR"}]' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.records' count '2'
	ps_expect json '.records[1].currency' equals '"EUR"'
}

# step: SC-2.6 Clear the advertisers
# plan: {"id":"SC-2.6","kind":"cli","name":"Clear the advertisers","cli":{"command":"sh","args":["-c","envstack data clear db.ads.advertisers --file examples/envstack-stores/stack/envstack.yaml >/dev/null && id=$(envstack data insert db.ads.advertisers '{\"name\":\"Acme\"}' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns \"{\\\"advertiser_id\\\":\\\"$id\\\",\\\"name\\\":\\\"Spring\\\",\\\"tags\\\":[\\\"video\\\",\\\"retail\\\"],\\\"budget\\\":12.5}\" --json --file examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.id","op":"equals","value":1}]}
step_6() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear db.ads.advertisers --file examples/envstack-stores/stack/envstack.yaml >/dev/null && id=$(envstack data insert db.ads.advertisers '\''{"name":"Acme"}'\'' --json --file examples/envstack-stores/stack/envstack.yaml | jq -r .record.id) && envstack data insert db.ads.campaigns "{\"advertiser_id\":\"$id\",\"name\":\"Spring\",\"tags\":[\"video\",\"retail\"],\"budget\":12.5}" --json --file examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.id' equals '1'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1
ps_run step_6 'SC-2.6' 0 0 || exit 1

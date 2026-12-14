#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Listing the stores and reading a schema
# plan: {"id":"SC-1","title":"Listing the stores and reading a schema","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the stack
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the stack","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-1.2 List the stores
# plan: {"id":"SC-1.2","kind":"cli","name":"List the stores","cli":{"command":"envstack","args":["data","stores","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stores","op":"count","value":5},{"subject":"json","path":"$.stores[0].name","op":"equals","value":"api"},{"subject":"json","path":"$.stores[0].kind","op":"equals","value":"http"},{"subject":"json","path":"$.stores[1].name","op":"equals","value":"cache"},{"subject":"json","path":"$.stores[1].kind","op":"equals","value":"redis"},{"subject":"json","path":"$.stores[2].name","op":"equals","value":"db.ads.advertisers"},{"subject":"json","path":"$.stores[3].name","op":"equals","value":"db.ads.campaigns"},{"subject":"json","path":"$.stores[3].kind","op":"equals","value":"postgres"},{"subject":"json","path":"$.stores[4].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.stores[4].kind","op":"equals","value":"wiremock"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'stores' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stores' count '5'
	ps_expect json '.stores[0].name' equals '"api"'
	ps_expect json '.stores[0].kind' equals '"http"'
	ps_expect json '.stores[1].name' equals '"cache"'
	ps_expect json '.stores[1].kind' equals '"redis"'
	ps_expect json '.stores[2].name' equals '"db.ads.advertisers"'
	ps_expect json '.stores[3].name' equals '"db.ads.campaigns"'
	ps_expect json '.stores[3].kind' equals '"postgres"'
	ps_expect json '.stores[4].name' equals '"platforms"'
	ps_expect json '.stores[4].kind' equals '"wiremock"'
}

# step: SC-1.3 Read the campaigns schema
# plan: {"id":"SC-1.3","kind":"cli","name":"Read the campaigns schema","cli":{"command":"envstack","args":["data","schema","db.ads.campaigns","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kind","op":"equals","value":"postgres"},{"subject":"json","path":"$.key[0]","op":"equals","value":"id"},{"subject":"json","path":"$.fields[0].default","op":"equals","value":"generated"},{"subject":"json","path":"$.fields[3].name","op":"equals","value":"status"},{"subject":"json","path":"$.fields[3].enum","op":"count","value":3},{"subject":"json","path":"$.fields[3].enum[1]","op":"equals","value":"live"},{"subject":"json","path":"$.fields","op":"count","value":6},{"subject":"json","path":"$.fields[4].nullable","op":"equals","value":true},{"subject":"json","path":"$.fields[5].type","op":"equals","value":"text[]"},{"subject":"json","path":"$.references[0].fields[0]","op":"equals","value":"advertiser_id"},{"subject":"json","path":"$.references[0].store","op":"equals","value":"db.ads.advertisers"},{"subject":"json","path":"$.references[0].to[0]","op":"equals","value":"id"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'schema' \
		--arg 'db.ads.campaigns' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kind' equals '"postgres"'
	ps_expect json '.key[0]' equals '"id"'
	ps_expect json '.fields[0].default' equals '"generated"'
	ps_expect json '.fields[3].name' equals '"status"'
	ps_expect json '.fields[3].enum' count '3'
	ps_expect json '.fields[3].enum[1]' equals '"live"'
	ps_expect json '.fields' count '6'
	ps_expect json '.fields[4].nullable' equals 'true'
	ps_expect json '.fields[5].type' equals '"text[]"'
	ps_expect json '.references[0].fields[0]' equals '"advertiser_id"'
	ps_expect json '.references[0].store' equals '"db.ads.advertisers"'
	ps_expect json '.references[0].to[0]' equals '"id"'
}

# step: SC-1.4 Read the advertisers schema
# plan: {"id":"SC-1.4","kind":"cli","name":"Read the advertisers schema","cli":{"command":"envstack","args":["data","schema","db.ads.advertisers","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields[0].default","op":"contains","value":"gen_random_uuid"},{"subject":"json","path":"$.fields[2].name","op":"equals","value":"currency"},{"subject":"json","path":"$.fields[2].check","op":"contains","value":"EUR"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'schema' \
		--arg 'db.ads.advertisers' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields[0].default' contains '"gen_random_uuid"'
	ps_expect json '.fields[2].name' equals '"currency"'
	ps_expect json '.fields[2].check' contains '"EUR"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

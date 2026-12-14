#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Infer drafts factories from tables, a topic schema and an OpenAPI file
# plan: {"id":"SC-1","title":"Infer drafts factories from tables, a topic schema and an OpenAPI file","covers":["REQ-1","REQ-2","REQ-3","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the console stack
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the console stack","cli":{"command":"sh","args":["-c","rm -rf examples/envstack-infer/stack/envstack && envstack up --json --file examples/envstack-infer/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies","op":"count","value":2},{"subject":"json","path":"$.services","op":"count","value":1}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf examples/envstack-infer/stack/envstack && envstack up --json --file examples/envstack-infer/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies' count '2'
	ps_expect json '.services' count '1'
}

# step: SC-1.2 Register the topic schema
# plan: {"id":"SC-1.2","kind":"cli","name":"Register the topic schema","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-infer/stack/envstack.yaml -- sh examples/envstack-infer/stack/scripts/register-schema.sh"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"registered the campaign-events schema"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-infer/stack/envstack.yaml -- sh examples/envstack-infer/stack/scripts/register-schema.sh'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"registered the campaign-events schema"'
}

# step: SC-1.3 Draft the factories
# plan: {"id":"SC-1.3","kind":"cli","name":"Draft the factories","cli":{"command":"envstack","args":["data","infer","--json","--file","examples/envstack-infer/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.files","op":"count","value":3},{"subject":"json","path":"$.files[0].file","op":"equals","value":"envstack/factories/db_console.yaml"},{"subject":"json","path":"$.files[0].written","op":"equals","value":true},{"subject":"json","path":"$.files[0].factories","op":"count","value":6},{"subject":"json","path":"$.files[1].factories[0]","op":"equals","value":"campaign_event"},{"subject":"json","path":"$.files[2].factories[0]","op":"equals","value":"create_campaign"},{"subject":"json","path":"$.skipped[0].store","op":"equals","value":"db.console.schema_migrations"},{"subject":"json","path":"$.guesses","op":"count","value":4},{"subject":"json","path":"$.guesses[0].field","op":"equals","value":"code"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'infer' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-infer/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.files' count '3'
	ps_expect json '.files[0].file' equals '"envstack/factories/db_console.yaml"'
	ps_expect json '.files[0].written' equals 'true'
	ps_expect json '.files[0].factories' count '6'
	ps_expect json '.files[1].factories[0]' equals '"campaign_event"'
	ps_expect json '.files[2].factories[0]' equals '"create_campaign"'
	ps_expect json '.skipped[0].store' equals '"db.console.schema_migrations"'
	ps_expect json '.guesses' count '4'
	ps_expect json '.guesses[0].field' equals '"code"'
}

# step: SC-1.4 Read the drafted rules
# plan: {"id":"SC-1.4","kind":"cli","name":"Read the drafted rules","cli":{"command":"sh","args":["-c","cat examples/envstack-infer/stack/envstack/factories/db_console.yaml && echo \"created_at lines: $(grep -c created_at examples/envstack-infer/stack/envstack/factories/db_console.yaml || true)\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"currency: USD"},{"subject":"stdout","op":"contains","value":"tier: { one_of: [standard, gold] }"},{"subject":"stdout","op":"contains","value":"kind: image  # guess"},{"subject":"stdout","op":"contains","value":"daily_budget_cents: { int: [100, 1000000] }"},{"subject":"stdout","op":"contains","value":"owner: { ref: user }"},{"subject":"stdout","op":"contains","value":"key: email"},{"subject":"stdout","op":"contains","value":"created_at lines: 0"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'cat examples/envstack-infer/stack/envstack/factories/db_console.yaml && echo "created_at lines: $(grep -c created_at examples/envstack-infer/stack/envstack/factories/db_console.yaml || true)"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"currency: USD"'
	ps_expect stdout '' contains '"tier: { one_of: [standard, gold] }"'
	ps_expect stdout '' contains '"kind: image  # guess"'
	ps_expect stdout '' contains '"daily_budget_cents: { int: [100, 1000000] }"'
	ps_expect stdout '' contains '"owner: { ref: user }"'
	ps_expect stdout '' contains '"key: email"'
	ps_expect stdout '' contains '"created_at lines: 0"'
}

# step: SC-1.5 Read the API factory
# plan: {"id":"SC-1.5","kind":"cli","name":"Read the API factory","cli":{"command":"sh","args":["-c","cat examples/envstack-infer/stack/envstack/factories/console_api.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"via: api"},{"subject":"stdout","op":"contains","value":"advertiser_id: { ref: advertiser }"},{"subject":"stdout","op":"contains","value":"path: \"/v1/advertisers/${advertiser_id}/campaigns\""},{"subject":"stdout","op":"contains","value":"capture: { id: \"$.campaign.id\" }"}]}
step_5() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'cat examples/envstack-infer/stack/envstack/factories/console_api.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"via: api"'
	ps_expect stdout '' contains '"advertiser_id: { ref: advertiser }"'
	ps_expect stdout '' contains '"path: \"/v1/advertisers/${advertiser_id}/campaigns\""'
	ps_expect stdout '' contains '"capture: { id: \"$.campaign.id\" }"'
}

# step: SC-1.6 Infer keeps what exists
# plan: {"id":"SC-1.6","kind":"cli","name":"Infer keeps what exists","cli":{"command":"sh","args":["-c","sum=$(cat examples/envstack-infer/stack/envstack/factories/*.yaml | cksum) && envstack data infer --json --file examples/envstack-infer/stack/envstack.yaml | jq -c '{again: (.files | length)}' && test \"$(cat examples/envstack-infer/stack/envstack/factories/*.yaml | cksum)\" = \"$sum\" && echo unchanged && envstack data infer --force --json --file examples/envstack-infer/stack/envstack.yaml | jq -c '{forced: .files[0].written}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"{\"again\":0}"},{"subject":"stdout","op":"contains","value":"unchanged"},{"subject":"stdout","op":"contains","value":"{\"forced\":true}"}]}
step_6() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'sum=$(cat examples/envstack-infer/stack/envstack/factories/*.yaml | cksum) && envstack data infer --json --file examples/envstack-infer/stack/envstack.yaml | jq -c '\''{again: (.files | length)}'\'' && test "$(cat examples/envstack-infer/stack/envstack/factories/*.yaml | cksum)" = "$sum" && echo unchanged && envstack data infer --force --json --file examples/envstack-infer/stack/envstack.yaml | jq -c '\''{forced: .files[0].written}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"{\"again\":0}"'
	ps_expect stdout '' contains '"unchanged"'
	ps_expect stdout '' contains '"{\"forced\":true}"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1
ps_run step_5 'SC-1.5' 0 0 || exit 1
ps_run step_6 'SC-1.6' 0 0 || exit 1

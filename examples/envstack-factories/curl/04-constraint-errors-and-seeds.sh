#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Constraint errors and seeds
# plan: {"id":"SC-4","title":"Constraint errors and seeds","covers":["REQ-3","REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 A campaign that breaks a constraint
# plan: {"id":"SC-4.1","kind":"cli","name":"A campaign that breaks a constraint","cli":{"command":"envstack","args":["data","make","campaign","big_budget","--set","advertiser_id=${acme.id}","--json","--file","examples/envstack-factories/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"factory campaign"},{"subject":"json","path":"$.error.message","op":"contains","value":"trait big_budget"},{"subject":"json","path":"$.error.message","op":"contains","value":"field daily_budget_cents"},{"subject":"json","path":"$.error.message","op":"contains","value":"campaigns_daily_budget_cents_check"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'make' \
		--arg 'campaign' \
		--arg 'big_budget' \
		--arg '--set' \
		--arg 'advertiser_id=${acme.id}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-factories/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"factory campaign"'
	ps_expect json '.error.message' contains '"trait big_budget"'
	ps_expect json '.error.message' contains '"field daily_budget_cents"'
	ps_expect json '.error.message' contains '"campaigns_daily_budget_cents_check"'
}

# step: SC-4.2 Same seed, same rows
# plan: {"id":"SC-4.2","kind":"cli","name":"Same seed, same rows","cli":{"command":"sh","args":["-c","envstack reset --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign:synced --seed 42 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign paused --seed 43 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && docker compose -p ads-main exec -T db psql -U console -At -c 'select name, time_zone from advertisers order by name; select name, objective, daily_budget_cents, start_date, platforms, status from campaigns order by name; select platform, status from campaign_sync order by platform' > /tmp/envstack-seed-1 && envstack reset --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign:synced --seed 42 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign paused --seed 43 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && docker compose -p ads-main exec -T db psql -U console -At -c 'select name, time_zone from advertisers order by name; select name, objective, daily_budget_cents, start_date, platforms, status from campaigns order by name; select platform, status from campaign_sync order by platform' > /tmp/envstack-seed-2 && diff /tmp/envstack-seed-1 /tmp/envstack-seed-2 && echo \"identical, $(wc -l < /tmp/envstack-seed-1) rows\" && cat /tmp/envstack-seed-1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"identical, 6 rows"},{"subject":"stdout","op":"contains","value":"social|synced"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack reset --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign:synced --seed 42 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign paused --seed 43 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && docker compose -p ads-main exec -T db psql -U console -At -c '\''select name, time_zone from advertisers order by name; select name, objective, daily_budget_cents, start_date, platforms, status from campaigns order by name; select platform, status from campaign_sync order by platform'\'' > /tmp/envstack-seed-1 && envstack reset --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign:synced --seed 42 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && envstack data make campaign paused --seed 43 --file examples/envstack-factories/stack/envstack.yaml >/dev/null && docker compose -p ads-main exec -T db psql -U console -At -c '\''select name, time_zone from advertisers order by name; select name, objective, daily_budget_cents, start_date, platforms, status from campaigns order by name; select platform, status from campaign_sync order by platform'\'' > /tmp/envstack-seed-2 && diff /tmp/envstack-seed-1 /tmp/envstack-seed-2 && echo "identical, $(wc -l < /tmp/envstack-seed-1) rows" && cat /tmp/envstack-seed-1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"identical, 6 rows"'
	ps_expect stdout '' contains '"social|synced"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

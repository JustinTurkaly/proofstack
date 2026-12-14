#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Load prints every key, and a seed gives the same rows
# plan: {"id":"SC-3","title":"Load prints every key, and a seed gives the same rows","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Load demo with seed 7
# plan: {"id":"SC-3.1","kind":"cli","name":"Load demo with seed 7","cli":{"command":"sh","args":["-c","envstack data load demo --seed 7 --json --file examples/envstack-datasets/stack/envstack.yaml | jq '. + {same_id: (.outputs.customer_id == .keys.ava)}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.dataset","op":"equals","value":"demo"},{"subject":"json","path":"$.datasets[0]","op":"equals","value":"customers"},{"subject":"json","path":"$.keys.vip","op":"exists"},{"subject":"json","path":"$.keys.ava_order_1","op":"exists"},{"subject":"json","path":"$.keys.ava_order_3","op":"exists"},{"subject":"json","path":"$.keys.ava_cart","op":"exists"},{"subject":"json","path":"$.same_id","op":"equals","value":true},{"subject":"json","path":"$.written","op":"equals","value":11},{"subject":"json","path":"$.reset.action","op":"equals","value":"saved"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data load demo --seed 7 --json --file examples/envstack-datasets/stack/envstack.yaml | jq '\''. + {same_id: (.outputs.customer_id == .keys.ava)}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.dataset' equals '"demo"'
	ps_expect json '.datasets[0]' equals '"customers"'
	ps_expect json '.keys.vip' exists
	ps_expect json '.keys.ava_order_1' exists
	ps_expect json '.keys.ava_order_3' exists
	ps_expect json '.keys.ava_cart' exists
	ps_expect json '.same_id' equals 'true'
	ps_expect json '.written' equals '11'
	ps_expect json '.reset.action' equals '"saved"'
}

# step: SC-3.2 Same seed, same rows
# plan: {"id":"SC-3.2","kind":"cli","name":"Same seed, same rows","cli":{"command":"sh","args":["-c","envstack data load demo --seed 7 --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c 'select id, name, email, tier from customers order by email; select id, customer_id, total_cents, status, placed_on from orders order by id' > /tmp/envstack-ds-1 && envstack data load demo --seed 7 --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c 'select id, name, email, tier from customers order by email; select id, customer_id, total_cents, status, placed_on from orders order by id' > /tmp/envstack-ds-2 && diff /tmp/envstack-ds-1 /tmp/envstack-ds-2 && echo \"identical, $(wc -l < /tmp/envstack-ds-1) rows\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"identical, 6 rows"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data load demo --seed 7 --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c '\''select id, name, email, tier from customers order by email; select id, customer_id, total_cents, status, placed_on from orders order by id'\'' > /tmp/envstack-ds-1 && envstack data load demo --seed 7 --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c '\''select id, name, email, tier from customers order by email; select id, customer_id, total_cents, status, placed_on from orders order by id'\'' > /tmp/envstack-ds-2 && diff /tmp/envstack-ds-1 /tmp/envstack-ds-2 && echo "identical, $(wc -l < /tmp/envstack-ds-1) rows"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"identical, 6 rows"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

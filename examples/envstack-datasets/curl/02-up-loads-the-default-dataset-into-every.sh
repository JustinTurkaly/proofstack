#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Up loads the default dataset into every store
# plan: {"id":"SC-2","title":"Up loads the default dataset into every store","covers":["REQ-2","REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Count the loaded records
# plan: {"id":"SC-2.1","kind":"cli","name":"Count the loaded records","cli":{"command":"sh","args":["-c","docker compose -p shop-main exec -T db psql -U shop -At -c \"select 'customers: ' || count(*) from customers; select 'orders: ' || count(*) from orders; select 'shipped: ' || count(*) from orders where status = 'shipped'\" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"customers: 2"},{"subject":"stdout","op":"contains","value":"orders: 4"},{"subject":"stdout","op":"contains","value":"shipped: 1"},{"subject":"stdout","op":"contains","value":"objects=1"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p shop-main exec -T db psql -U shop -At -c "select '\''customers: '\'' || count(*) from customers; select '\''orders: '\'' || count(*) from orders; select '\''shipped: '\'' || count(*) from orders where status = '\''shipped'\''" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"customers: 2"'
	ps_expect stdout '' contains '"orders: 4"'
	ps_expect stdout '' contains '"shipped: 1"'
	ps_expect stdout '' contains '"objects=1"'
}

# step: SC-2.2 Read the outputs
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the outputs","cli":{"command":"sh","args":["-c","id=$(envstack env --file examples/envstack-datasets/stack/envstack.yaml | sed -n 's/^customer_id=//p') && test -n \"$id\" && docker compose -p shop-main exec -T db psql -U shop -At -c \"select 'customer_id is ' || name || ', ' || email from customers where id = '$id'\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"customer_id is "},{"subject":"stdout","op":"contains","value":"customer1@example.com"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'id=$(envstack env --file examples/envstack-datasets/stack/envstack.yaml | sed -n '\''s/^customer_id=//p'\'') && test -n "$id" && docker compose -p shop-main exec -T db psql -U shop -At -c "select '\''customer_id is '\'' || name || '\'', '\'' || email from customers where id = '\''$id'\''"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"customer_id is "'
	ps_expect stdout '' contains '"customer1@example.com"'
}

# step: SC-2.3 Read the first order event
# plan: {"id":"SC-2.3","kind":"cli","name":"Read the first order event","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/examinemessage?initialPosition=earliest&messagePosition=1\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.type","op":"equals","value":"order.placed"},{"subject":"json","path":"$.customer_id","op":"exists"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/examinemessage?initialPosition=earliest&messagePosition=1"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.type' equals '"order.placed"'
	ps_expect json '.customer_id' exists
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

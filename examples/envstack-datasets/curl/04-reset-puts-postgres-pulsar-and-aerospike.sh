#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Reset puts Postgres, Pulsar and Aerospike back to the dataset
# plan: {"id":"SC-4","title":"Reset puts Postgres, Pulsar and Aerospike back to the dataset","covers":["REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Make records on top of the dataset
# plan: {"id":"SC-4.1","kind":"cli","name":"Make records on top of the dataset","cli":{"command":"sh","args":["-c","envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c 'curl -fsS -X PUT \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/subscription/checker\"' && envstack data make customer --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && envstack data make cart --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && envstack data make order --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c \"select 'customers: ' || count(*) from customers; select 'orders: ' || count(*) from orders; select 'shipped: ' || count(*) from orders where status = 'shipped'\" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"customers: 5"},{"subject":"stdout","op":"contains","value":"orders: 5"},{"subject":"stdout","op":"contains","value":"objects=2"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c '\''curl -fsS -X PUT "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/subscription/checker"'\'' && envstack data make customer --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && envstack data make cart --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && envstack data make order --file examples/envstack-datasets/stack/envstack.yaml >/dev/null && docker compose -p shop-main exec -T db psql -U shop -At -c "select '\''customers: '\'' || count(*) from customers; select '\''orders: '\'' || count(*) from orders; select '\''shipped: '\'' || count(*) from orders where status = '\''shipped'\''" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"customers: 5"'
	ps_expect stdout '' contains '"orders: 5"'
	ps_expect stdout '' contains '"objects=2"'
}

# step: SC-4.2 Reset the stack
# plan: {"id":"SC-4.2","kind":"cli","name":"Reset the stack","cli":{"command":"envstack","args":["reset","--json","--file","examples/envstack-datasets/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.reset.stores","op":"count","value":3},{"subject":"json","path":"$.reset.stores[0].state","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.stores[0].detail","op":"contains","value":"wrote 4 records again"},{"subject":"json","path":"$.reset.stores[1].state","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.stores[2].state","op":"equals","value":"restored"},{"subject":"json","path":"$.reset.stores[2].detail","op":"contains","value":"wrote 1 record again"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'reset' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-datasets/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.reset.stores' count '3'
	ps_expect json '.reset.stores[0].state' equals '"restored"'
	ps_expect json '.reset.stores[0].detail' contains '"wrote 4 records again"'
	ps_expect json '.reset.stores[1].state' equals '"restored"'
	ps_expect json '.reset.stores[2].state' equals '"restored"'
	ps_expect json '.reset.stores[2].detail' contains '"wrote 1 record again"'
}

# step: SC-4.3 Count after reset
# plan: {"id":"SC-4.3","kind":"cli","name":"Count after reset","cli":{"command":"sh","args":["-c","docker compose -p shop-main exec -T db psql -U shop -At -c \"select 'customers: ' || count(*) from customers; select 'orders: ' || count(*) from orders; select 'shipped: ' || count(*) from orders where status = 'shipped'\" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1 && echo \"backlog: $(envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/stats\"' | jq .subscriptions.checker.msgBacklog)\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"customers: 2"},{"subject":"stdout","op":"contains","value":"orders: 4"},{"subject":"stdout","op":"contains","value":"objects=1"},{"subject":"stdout","op":"contains","value":"backlog: 4"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p shop-main exec -T db psql -U shop -At -c "select '\''customers: '\'' || count(*) from customers; select '\''orders: '\'' || count(*) from orders; select '\''shipped: '\'' || count(*) from orders where status = '\''shipped'\''" && docker compose -p shop-main exec -T kv asinfo -v sets/test/carts | cut -d: -f1 && echo "backlog: $(envstack exec --file examples/envstack-datasets/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/order-events/stats"'\'' | jq .subscriptions.checker.msgBacklog)"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"customers: 2"'
	ps_expect stdout '' contains '"orders: 4"'
	ps_expect stdout '' contains '"objects=1"'
	ps_expect stdout '' contains '"backlog: 4"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1

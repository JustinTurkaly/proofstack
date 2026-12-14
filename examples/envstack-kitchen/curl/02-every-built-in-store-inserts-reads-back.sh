#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Every built-in store inserts, reads back, describes itself and clears
# plan: {"id":"SC-2","title":"Every built-in store inserts, reads back, describes itself and clears","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Postgres: insert
# plan: {"id":"SC-2.1","kind":"cli","name":"Postgres: insert","cli":{"command":"envstack","args":["data","insert","db.shop.orders","{\"id\":1,\"item\":\"pen\"}","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.item","op":"equals","value":"pen"},{"subject":"json","path":"$.record.placed_at","op":"exists"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'db.shop.orders' \
		--arg '{"id":1,"item":"pen"}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.item' equals '"pen"'
	ps_expect json '.record.placed_at' exists
}

# step: SC-2.2 Postgres: clear
# plan: {"id":"SC-2.2","kind":"cli","name":"Postgres: clear","cli":{"command":"sh","args":["-c","envstack data clear db.shop.orders --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data insert db.shop.orders '{\"id\":1,\"item\":\"pen\"}' --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.id","op":"equals","value":1}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear db.shop.orders --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data insert db.shop.orders '\''{"id":1,"item":"pen"}'\'' --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.id' equals '1'
}

# step: SC-2.3 Redis: insert and describe
# plan: {"id":"SC-2.3","kind":"cli","name":"Redis: insert and describe","cli":{"command":"sh","args":["-c","envstack data insert cache '{\"key\":\"conf:1\",\"value\":\"on\"}' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema 'cache.conf:*' --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":1},{"subject":"json","path":"$.fields[0].type","op":"equals","value":"string"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert cache '\''{"key":"conf:1","value":"on"}'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema '\''cache.conf:*'\'' --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '1'
	ps_expect json '.fields[0].type' equals '"string"'
}

# step: SC-2.4 Redis: clear
# plan: {"id":"SC-2.4","kind":"cli","name":"Redis: clear","cli":{"command":"sh","args":["-c","envstack data clear 'cache.conf:*' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema 'cache.conf:*' --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":0}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear '\''cache.conf:*'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema '\''cache.conf:*'\'' --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '0'
}

# step: SC-2.5 Aerospike: insert
# plan: {"id":"SC-2.5","kind":"cli","name":"Aerospike: insert","cli":{"command":"envstack","args":["data","insert","kv.test.conf","{\"key\":\"u1\",\"bins\":{\"name\":\"Ada\",\"age\":36,\"tags\":[\"a\",\"b\"],\"prefs\":{\"dark\":true}},\"ttl_s\":3600}","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.record.bins.name","op":"equals","value":"Ada"},{"subject":"json","path":"$.record.bins.age","op":"equals","value":36},{"subject":"json","path":"$.record.bins.tags[1]","op":"equals","value":"b"},{"subject":"json","path":"$.record.bins.prefs.dark","op":"equals","value":true},{"subject":"json","path":"$.record.ttl_s","op":"at_most","value":3600},{"subject":"json","path":"$.record.generation","op":"equals","value":1}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'kv.test.conf' \
		--arg '{"key":"u1","bins":{"name":"Ada","age":36,"tags":["a","b"],"prefs":{"dark":true}},"ttl_s":3600}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.record.bins.name' equals '"Ada"'
	ps_expect json '.record.bins.age' equals '36'
	ps_expect json '.record.bins.tags[1]' equals '"b"'
	ps_expect json '.record.bins.prefs.dark' equals 'true'
	ps_expect json '.record.ttl_s' at_most '3600'
	ps_expect json '.record.generation' equals '1'
}

# step: SC-2.6 Aerospike: describe
# plan: {"id":"SC-2.6","kind":"cli","name":"Aerospike: describe","cli":{"command":"envstack","args":["data","schema","kv.test.conf","--json","--file","examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":4},{"subject":"json","path":"$.fields[0].name","op":"equals","value":"age"},{"subject":"json","path":"$.fields[0].type","op":"equals","value":"integer"},{"subject":"json","path":"$.fields[2].type","op":"equals","value":"map"},{"subject":"json","path":"$.fields[3].type","op":"equals","value":"list"}]}
step_6() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'schema' \
		--arg 'kv.test.conf' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '4'
	ps_expect json '.fields[0].name' equals '"age"'
	ps_expect json '.fields[0].type' equals '"integer"'
	ps_expect json '.fields[2].type' equals '"map"'
	ps_expect json '.fields[3].type' equals '"list"'
}

# step: SC-2.7 Aerospike: clear
# plan: {"id":"SC-2.7","kind":"cli","name":"Aerospike: clear","cli":{"command":"sh","args":["-c","envstack data clear kv.test.conf --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema kv.test.conf --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":0},{"subject":"json","path":"$.note","op":"contains","value":"0 sampled records"}]}
step_7() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear kv.test.conf --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema kv.test.conf --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '0'
	ps_expect json '.note' contains '"0 sampled records"'
}

# step: SC-2.8 Pulsar: insert and describe
# plan: {"id":"SC-2.8","kind":"cli","name":"Pulsar: insert and describe","cli":{"command":"sh","args":["-c","envstack data insert bus.audit '{\"value\":\"first\"}' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-kitchen/stack/envstack.yaml -- sh -c 'curl -fsS -X PUT \"$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/audit/subscription/checker\"' && envstack data insert bus.audit '{\"value\":{\"step\":2},\"key\":\"k2\",\"properties\":{\"src\":\"plan\"}}' --json --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data insert bus.audit '{\"value\":\"third\"}' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema bus.audit --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kind","op":"equals","value":"pulsar"},{"subject":"json","path":"$.fields[0].type","op":"equals","value":"string"},{"subject":"json","path":"$.note","op":"contains","value":"checker 2"}]}
step_8() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert bus.audit '\''{"value":"first"}'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-kitchen/stack/envstack.yaml -- sh -c '\''curl -fsS -X PUT "$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/audit/subscription/checker"'\'' && envstack data insert bus.audit '\''{"value":{"step":2},"key":"k2","properties":{"src":"plan"}}'\'' --json --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data insert bus.audit '\''{"value":"third"}'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema bus.audit --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kind' equals '"pulsar"'
	ps_expect json '.fields[0].type' equals '"string"'
	ps_expect json '.note' contains '"checker 2"'
}

# step: SC-2.9 Pulsar: clear
# plan: {"id":"SC-2.9","kind":"cli","name":"Pulsar: clear","cli":{"command":"sh","args":["-c","envstack data clear bus.audit --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema bus.audit --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.note","op":"contains","value":"checker 0"}]}
step_9() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear bus.audit --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema bus.audit --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.note' contains '"checker 0"'
}

# step: SC-2.10 WireMock: insert and clear
# plan: {"id":"SC-2.10","kind":"cli","name":"WireMock: insert and clear","cli":{"command":"sh","args":["-c","envstack data insert rates '{\"request\":{\"method\":\"GET\",\"url\":\"/tax\"},\"response\":{\"status\":200}}' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data clear rates --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema rates --json --file examples/envstack-kitchen/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":1},{"subject":"json","path":"$.fields[0].name","op":"equals","value":"GET /rate"}]}
step_10() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert rates '\''{"request":{"method":"GET","url":"/tax"},"response":{"status":200}}'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data clear rates --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack data schema rates --json --file examples/envstack-kitchen/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '1'
	ps_expect json '.fields[0].name' equals '"GET /rate"'
}

# step: SC-2.11 Service API: insert
# plan: {"id":"SC-2.11","kind":"cli","name":"Service API: insert","cli":{"command":"sh","args":["-c","envstack data insert writer '{\"path\":\"/orders?id=5&item=pen\"}' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-kitchen/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_reader_url/orders/5\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"stores_agree\":true"}]}
step_11() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert writer '\''{"path":"/orders?id=5&item=pen"}'\'' --file examples/envstack-kitchen/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-kitchen/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_reader_url/orders/5"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"stores_agree\":true"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1
ps_run step_5 'SC-2.5' 0 0 || exit 1
ps_run step_6 'SC-2.6' 0 0 || exit 1
ps_run step_7 'SC-2.7' 0 0 || exit 1
ps_run step_8 'SC-2.8' 0 0 || exit 1
ps_run step_9 'SC-2.9' 0 0 || exit 1
ps_run step_10 'SC-2.10' 0 0 || exit 1
ps_run step_11 'SC-2.11' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Redis keys, mock stubs and a service's API
# plan: {"id":"SC-3","title":"Redis keys, mock stubs and a service's API","covers":["REQ-6","REQ-7","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Write two Redis keys
# plan: {"id":"SC-3.1","kind":"cli","name":"Write two Redis keys","cli":{"command":"sh","args":["-c","envstack data insert cache '{\"key\":\"session:1\",\"value\":{\"user\":\"ada\"},\"ttl_ms\":60000}' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data insert cache '{\"key\":\"flags\",\"value\":[\"a\",\"b\"]}' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":2},{"subject":"json","path":"$.fields[0].name","op":"equals","value":"flags"},{"subject":"json","path":"$.fields[0].type","op":"equals","value":"set"},{"subject":"json","path":"$.fields[1].name","op":"equals","value":"session:1"},{"subject":"json","path":"$.fields[1].type","op":"equals","value":"hash"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert cache '\''{"key":"session:1","value":{"user":"ada"},"ttl_ms":60000}'\'' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data insert cache '\''{"key":"flags","value":["a","b"]}'\'' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '2'
	ps_expect json '.fields[0].name' equals '"flags"'
	ps_expect json '.fields[0].type' equals '"set"'
	ps_expect json '.fields[1].name' equals '"session:1"'
	ps_expect json '.fields[1].type' equals '"hash"'
}

# step: SC-3.2 Clear one key pattern
# plan: {"id":"SC-3.2","kind":"cli","name":"Clear one key pattern","cli":{"command":"sh","args":["-c","envstack data clear 'cache.session:*' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":1},{"subject":"json","path":"$.note","op":"contains","value":"keys matching *: 1"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear '\''cache.session:*'\'' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '1'
	ps_expect json '.note' contains '"keys matching *: 1"'
}

# step: SC-3.3 Add a WireMock stub
# plan: {"id":"SC-3.3","kind":"cli","name":"Add a WireMock stub","cli":{"command":"sh","args":["-c","envstack data insert platforms '{\"request\":{\"method\":\"GET\",\"url\":\"/budgets\"},\"response\":{\"status\":200,\"jsonBody\":{\"left\":5}}}' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-stores/stack/envstack.yaml -- sh -c 'curl -fsS \"$PROOFSTACK_VAR_platforms_url/budgets\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"left\":5"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data insert platforms '\''{"request":{"method":"GET","url":"/budgets"},"response":{"status":200,"jsonBody":{"left":5}}}'\'' --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-stores/stack/envstack.yaml -- sh -c '\''curl -fsS "$PROOFSTACK_VAR_platforms_url/budgets"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"left\":5"'
}

# step: SC-3.4 Read the mock's stubs
# plan: {"id":"SC-3.4","kind":"cli","name":"Read the mock's stubs","cli":{"command":"envstack","args":["data","schema","platforms","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.fields","op":"count","value":2},{"subject":"json","path":"$.note","op":"equals","value":"2 stubs"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'schema' \
		--arg 'platforms' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.fields' count '2'
	ps_expect json '.note' equals '"2 stubs"'
}

# step: SC-3.5 Clear the mock
# plan: {"id":"SC-3.5","kind":"cli","name":"Clear the mock","cli":{"command":"sh","args":["-c","envstack data clear platforms --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-stores/stack/envstack.yaml -- sh -c 'curl -s -o /dev/null -w \"%{http_code} \" \"$PROOFSTACK_VAR_platforms_url/budgets\"; curl -s -o /dev/null -w \"%{http_code}\" \"$PROOFSTACK_VAR_platforms_url/campaigns\"'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"404 200"}]}
step_5() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack data clear platforms --file examples/envstack-stores/stack/envstack.yaml >/dev/null && envstack exec --file examples/envstack-stores/stack/envstack.yaml -- sh -c '\''curl -s -o /dev/null -w "%{http_code} " "$PROOFSTACK_VAR_platforms_url/budgets"; curl -s -o /dev/null -w "%{http_code}" "$PROOFSTACK_VAR_platforms_url/campaigns"'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"404 200"'
}

# step: SC-3.6 Insert through the service
# plan: {"id":"SC-3.6","kind":"cli","name":"Insert through the service","cli":{"command":"envstack","args":["data","insert","api","{\"path\":\"/advertisers\",\"body\":{\"name\":\"Acme\"}}","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kind","op":"equals","value":"http"},{"subject":"json","path":"$.record.status","op":"equals","value":201},{"subject":"json","path":"$.record.body.name","op":"equals","value":"Acme"}]}
step_6() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'api' \
		--arg '{"path":"/advertisers","body":{"name":"Acme"}}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kind' equals '"http"'
	ps_expect json '.record.status' equals '201'
	ps_expect json '.record.body.name' equals '"Acme"'
}

# step: SC-3.7 Insert a record the service refuses
# plan: {"id":"SC-3.7","kind":"cli","name":"Insert a record the service refuses","cli":{"command":"envstack","args":["data","insert","api","{\"path\":\"/advertisers\",\"body\":{}}","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"answered 400"},{"subject":"json","path":"$.error.message","op":"contains","value":"name is required"}]}
step_7() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'insert' \
		--arg 'api' \
		--arg '{"path":"/advertisers","body":{}}' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"answered 400"'
	ps_expect json '.error.message' contains '"name is required"'
}

# step: SC-3.8 Clear the service
# plan: {"id":"SC-3.8","kind":"cli","name":"Clear the service","cli":{"command":"envstack","args":["data","clear","api","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"nothing envstack can clear"}]}
step_8() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'clear' \
		--arg 'api' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"nothing envstack can clear"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1
ps_run step_4 'SC-3.4' 0 0 || exit 1
ps_run step_5 'SC-3.5' 0 0 || exit 1
ps_run step_6 'SC-3.6' 0 0 || exit 1
ps_run step_7 'SC-3.7' 0 0 || exit 1
ps_run step_8 'SC-3.8' 0 0 || exit 1

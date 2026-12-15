#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A missing key, set, namespace or topic fails the step and says which
# plan: {"id":"SC-3","title":"A missing key, set, namespace or topic fails the step and says which","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Read five things that aren't there
# plan: {"id":"SC-3.1","kind":"cli","name":"Read five things that aren't there","covers":["REQ-6"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/data-steps-missing && cp -r examples/data-steps/fixtures/missing /tmp/data-steps-missing && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datasteps -o /tmp/data-steps-missing.json /tmp/data-steps-missing >&2; jq '{status, m: (.scenarios | map({key: (.id | sub(\"M-\"; \"m\")), value: {status: .steps[0].status, error: .steps[0].error}}) | from_entries)}' /tmp/data-steps-missing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m1.error","op":"equals","value":"Redis has no key \"order:none\""},{"subject":"json","path":"$.m.m2.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m2.error","op":"equals","value":"Aerospike has no record with key 999999 in test.orders"},{"subject":"json","path":"$.m.m3.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m3.error","op":"equals","value":"Aerospike has no set \"nosuchset\" in namespace \"test\""},{"subject":"json","path":"$.m.m4.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m4.error","op":"equals","value":"Aerospike has no namespace \"nope\""},{"subject":"json","path":"$.m.m5.status","op":"equals","value":"failed"},{"subject":"json","path":"$.m.m5.error","op":"equals","value":"Pulsar has no topic \"public/default/no-such-topic\""}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/data-steps-missing && cp -r examples/data-steps/fixtures/missing /tmp/data-steps-missing && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datasteps -o /tmp/data-steps-missing.json /tmp/data-steps-missing >&2; jq '\''{status, m: (.scenarios | map({key: (.id | sub("M-"; "m")), value: {status: .steps[0].status, error: .steps[0].error}}) | from_entries)}'\'' /tmp/data-steps-missing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"failed"'
	ps_expect json '.m.m1.status' equals '"failed"'
	ps_expect json '.m.m1.error' equals '"Redis has no key \"order:none\""'
	ps_expect json '.m.m2.status' equals '"failed"'
	ps_expect json '.m.m2.error' equals '"Aerospike has no record with key 999999 in test.orders"'
	ps_expect json '.m.m3.status' equals '"failed"'
	ps_expect json '.m.m3.error' equals '"Aerospike has no set \"nosuchset\" in namespace \"test\""'
	ps_expect json '.m.m4.status' equals '"failed"'
	ps_expect json '.m.m4.error' equals '"Aerospike has no namespace \"nope\""'
	ps_expect json '.m.m5.status' equals '"failed"'
	ps_expect json '.m.m5.error' equals '"Pulsar has no topic \"public/default/no-such-topic\""'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

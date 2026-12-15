#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Orders written now and later pass the same checks in Postgres and Pulsar
# plan: {"id":"SC-1","title":"Orders written now and later pass the same checks in Postgres and Pulsar","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Place orders 210 and 211 and check Postgres and Pulsar
# plan: {"id":"SC-1.1","kind":"cli","name":"Place orders 210 and 211 and check Postgres and Pulsar","covers":["REQ-1","REQ-2","REQ-3"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/data-checks-checks && cp -r examples/data-checks/fixtures/checks /tmp/data-checks-checks && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datachecks -o /tmp/data-checks-checks.json --html out/evidence-data-checks-checks.html /tmp/data-checks-checks >&2; jq '{status, s: (.scenarios[0].steps | map({key: (.id | sub(\"C-1.\"; \"s\")), value: .}) | from_entries)}' /tmp/data-checks-checks.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s2.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s2.expects[0].subject","op":"equals","value":"rows"},{"subject":"json","path":"$.s.s2.expects[0].op","op":"equals","value":"match"},{"subject":"json","path":"$.s.s2.expects[1].path","op":"equals","value":"where id = 210"},{"subject":"json","path":"$.s.s4.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s4.tries","op":"greater_than","value":1},{"subject":"json","path":"$.s.s4.waited_ms","op":"at_least","value":1000},{"subject":"json","path":"$.s.s4.query.row_count","op":"equals","value":1},{"subject":"json","path":"$.s.s5.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.s5.query.store","op":"equals","value":"pulsar"},{"subject":"json","path":"$.s.s5.expects[1].op","op":"equals","value":"absent"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/data-checks-checks && cp -r examples/data-checks/fixtures/checks /tmp/data-checks-checks && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datachecks -o /tmp/data-checks-checks.json --html out/evidence-data-checks-checks.html /tmp/data-checks-checks >&2; jq '\''{status, s: (.scenarios[0].steps | map({key: (.id | sub("C-1."; "s")), value: .}) | from_entries)}'\'' /tmp/data-checks-checks.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.s.s2.status' equals '"passed"'
	ps_expect json '.s.s2.expects[0].subject' equals '"rows"'
	ps_expect json '.s.s2.expects[0].op' equals '"match"'
	ps_expect json '.s.s2.expects[1].path' equals '"where id = 210"'
	ps_expect json '.s.s4.status' equals '"passed"'
	ps_expect json '.s.s4.tries' greater_than '1'
	ps_expect json '.s.s4.waited_ms' at_least '1000'
	ps_expect json '.s.s4.query.row_count' equals '1'
	ps_expect json '.s.s5.status' equals '"passed"'
	ps_expect json '.s.s5.query.store' equals '"pulsar"'
	ps_expect json '.s.s5.expects[1].op' equals '"absent"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Failing checks say what differed
# plan: {"id":"SC-2","title":"Failing checks say what differed","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the checks that fail on purpose
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the checks that fail on purpose","covers":["REQ-1","REQ-2","REQ-3"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/data-checks-failing && cp -r examples/data-checks/fixtures/failing /tmp/data-checks-failing && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datachecks -o /tmp/data-checks-failing.json /tmp/data-checks-failing >&2; jq '{status, f: (.scenarios | map({key: (.id | sub(\"F-\"; \"f\")), value: .steps[-1]}) | from_entries)}' /tmp/data-checks-failing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"failed"},{"subject":"json","path":"$.f.f1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.f.f1.expects[0].message","op":"equals","value":"closest is row 0: item is \"kettle\", not \"teapot\""},{"subject":"json","path":"$.f.f2.status","op":"equals","value":"failed"},{"subject":"json","path":"$.f.f2.expects[0].message","op":"starts_with","value":"found 1 row where key = \"212\", first"},{"subject":"json","path":"$.f.f3.status","op":"equals","value":"failed"},{"subject":"json","path":"$.f.f3.error","op":"starts_with","value":"still failing after waiting"},{"subject":"json","path":"$.f.f3.waited_ms","op":"at_least","value":1000},{"subject":"json","path":"$.f.f3.expects[0].message","op":"equals","value":"found 0 rows; the read returned 0 rows"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/data-checks-failing && cp -r examples/data-checks/fixtures/failing /tmp/data-checks-failing && mkdir -p out && proofstack run --stack examples/envstack-kitchen/stack/envstack.yaml --instance datachecks -o /tmp/data-checks-failing.json /tmp/data-checks-failing >&2; jq '\''{status, f: (.scenarios | map({key: (.id | sub("F-"; "f")), value: .steps[-1]}) | from_entries)}'\'' /tmp/data-checks-failing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"failed"'
	ps_expect json '.f.f1.status' equals '"failed"'
	ps_expect json '.f.f1.expects[0].message' equals '"closest is row 0: item is \"kettle\", not \"teapot\""'
	ps_expect json '.f.f2.status' equals '"failed"'
	ps_expect json '.f.f2.expects[0].message' starts_with '"found 1 row where key = \"212\", first"'
	ps_expect json '.f.f3.status' equals '"failed"'
	ps_expect json '.f.f3.error' starts_with '"still failing after waiting"'
	ps_expect json '.f.f3.waited_ms' at_least '1000'
	ps_expect json '.f.f3.expects[0].message' equals '"found 0 rows; the read returned 0 rows"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

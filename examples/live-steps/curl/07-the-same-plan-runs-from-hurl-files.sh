#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-7 The same plan runs from Hurl files
# plan: {"id":"SC-7","title":"The same plan runs from Hurl files","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-7.1 Write the chat scenarios as Hurl, read them back and run them
# plan: {"id":"SC-7.1","kind":"cli","name":"Write the chat scenarios as Hurl, read them back and run them","cli":{"command":"sh","args":["-c","rm -rf /tmp/live-hurl && proofstack emit --to hurl -o /tmp/live-hurl examples/live-steps/fixtures/chat.json >&2 && proofstack read /tmp/live-hurl | jq -S 'del(.. | .source?)' > /tmp/live-back.json && jq -S . examples/live-steps/fixtures/chat.json | diff - /tmp/live-back.json >&2 || exit 1; livechat -addr 127.0.0.1:8128 & pid=$!; sleep 1; PROOFSTACK_VAR_base_url=http://127.0.0.1:8128 proofstack run -o /tmp/live-hurl.json /tmp/live-hurl >&2; kill $pid; jq '{status, format, summary}' /tmp/live-hurl.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.format","op":"equals","value":"hurl"},{"subject":"json","path":"$.summary.passed","op":"equals","value":16}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/live-hurl && proofstack emit --to hurl -o /tmp/live-hurl examples/live-steps/fixtures/chat.json >&2 && proofstack read /tmp/live-hurl | jq -S '\''del(.. | .source?)'\'' > /tmp/live-back.json && jq -S . examples/live-steps/fixtures/chat.json | diff - /tmp/live-back.json >&2 || exit 1; livechat -addr 127.0.0.1:8128 & pid=$!; sleep 1; PROOFSTACK_VAR_base_url=http://127.0.0.1:8128 proofstack run -o /tmp/live-hurl.json /tmp/live-hurl >&2; kill $pid; jq '\''{status, format, summary}'\'' /tmp/live-hurl.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.format' equals '"hurl"'
	ps_expect json '.summary.passed' equals '16'
}

ps_run step_1 'SC-7.1' 0 0 || exit 1

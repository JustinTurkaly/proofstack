#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Same Run IR whichever way
# plan: {"id":"SC-3","title":"Same Run IR whichever way","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run the demo suite with the local Hurl
# plan: {"id":"SC-3.1","kind":"cli","name":"Run the demo suite with the local Hurl","cli":{"command":"sh","args":["-c","rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=fetch,container proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/local.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=fetch,container proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/local.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
}

# step: SC-3.2 Compare the three Run IRs, leaving out times, dates and order numbers
# plan: {"id":"SC-3.2","kind":"cli","name":"Compare the three Run IRs, leaving out times, dates and order numbers","cli":{"command":"sh","args":["-c","cd /tmp/h181/ir && for w in fetch container local; do jq -S 'walk(if type == \"object\" then with_entries(select(.key | test(\"(_ms|_at)$\") | not)) else . end) | walk(if type == \"array\" then map(select(type != \"object\" or .name != \"Date\")) elif type == \"string\" then gsub(\"ord-[0-9]+\"; \"ord-N\") else . end)' $w.json > $w.norm; done && cmp fetch.norm container.norm && cmp fetch.norm local.norm && echo same"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"same"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'cd /tmp/h181/ir && for w in fetch container local; do jq -S '\''walk(if type == "object" then with_entries(select(.key | test("(_ms|_at)$") | not)) else . end) | walk(if type == "array" then map(select(type != "object" or .name != "Date")) elif type == "string" then gsub("ord-[0-9]+"; "ord-N") else . end)'\'' $w.json > $w.norm; done && cmp fetch.norm container.norm && cmp fetch.norm local.norm && echo same'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"same"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

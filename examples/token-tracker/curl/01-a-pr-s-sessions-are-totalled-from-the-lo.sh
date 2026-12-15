#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A PR's sessions are totalled from the logs
# plan: {"id":"SC-1","title":"A PR's sessions are totalled from the logs","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Collect PR 41's usage for the shop's folders, with its CI minutes
# plan: {"id":"SC-1.1","kind":"cli","name":"Collect PR 41's usage for the shop's folders, with its CI minutes","cli":{"command":"sh","args":["-c","proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --branch claude/honey-901-price-rounding --pr 41 --cwd /work/shop,/work/shop-review --ci examples/token-tracker/fixtures/ci-41.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.usage.ticket","op":"equals","value":"HONEY-901"},{"subject":"json","path":"$.usage.pr","op":"equals","value":41},{"subject":"json","path":"$.usage.sessions[0].id","op":"equals","value":"s-build"},{"subject":"json","path":"$.usage.sessions[1].id","op":"equals","value":"s-review"},{"subject":"json","path":"$.usage.sessions[0].calls","op":"equals","value":2},{"subject":"json","path":"$.usage.seconds","op":"equals","value":1800},{"subject":"json","path":"$.usage.models","op":"equals","value":[{"model":"example-model-large","calls":2,"tokens":{"input":30,"output":500,"cache_read":3000,"cache_write":500}},{"model":"example-model-small","calls":2,"tokens":{"input":10,"output":100,"cache_read":800,"cache_write":100}}]},{"subject":"json","path":"$.usage.tokens","op":"equals","value":{"input":40,"output":600,"cache_read":3800,"cache_write":600}},{"subject":"json","path":"$.usage.ci","op":"equals","value":{"minutes":14,"runs":3,"rate":0.006,"cost":0.08}},{"subject":"json","path":"$.usage.unknown","op":"exists","not":true}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --branch claude/honey-901-price-rounding --pr 41 --cwd /work/shop,/work/shop-review --ci examples/token-tracker/fixtures/ci-41.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.usage.ticket' equals '"HONEY-901"'
	ps_expect json '.usage.pr' equals '41'
	ps_expect json '.usage.sessions[0].id' equals '"s-build"'
	ps_expect json '.usage.sessions[1].id' equals '"s-review"'
	ps_expect json '.usage.sessions[0].calls' equals '2'
	ps_expect json '.usage.seconds' equals '1800'
	ps_expect json '.usage.models' equals '[{"model":"example-model-large","calls":2,"tokens":{"input":30,"output":500,"cache_read":3000,"cache_write":500}},{"model":"example-model-small","calls":2,"tokens":{"input":10,"output":100,"cache_read":800,"cache_write":100}}]'
	ps_expect json '.usage.tokens' equals '{"input":40,"output":600,"cache_read":3800,"cache_write":600}'
	ps_expect json '.usage.ci' equals '{"minutes":14,"runs":3,"rate":0.006,"cost":0.08}'
	ps_expect --not json '.usage.unknown' exists
}

# step: SC-1.2 With --cwd any, the other repo's session on the same branch name counts too
# plan: {"id":"SC-1.2","kind":"cli","name":"With --cwd any, the other repo's session on the same branch name counts too","cli":{"command":"sh","args":["-c","proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-901-price-rounding"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.usage.sessions[0].id","op":"equals","value":"s-elsewhere"},{"subject":"json","path":"$.usage.seconds","op":"equals","value":1860},{"subject":"json","path":"$.usage.unknown","op":"equals","value":["CI minutes: not added (pass --ci with scripts/actions-cost --pr N --json)"]}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-901-price-rounding'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.usage.sessions[0].id' equals '"s-elsewhere"'
	ps_expect json '.usage.seconds' equals '1860'
	ps_expect json '.usage.unknown' equals '["CI minutes: not added (pass --ci with scripts/actions-cost --pr N --json)"]'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

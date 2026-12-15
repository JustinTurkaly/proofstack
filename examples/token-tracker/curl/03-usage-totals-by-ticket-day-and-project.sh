#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Usage totals by ticket, day and project
# plan: {"id":"SC-3","title":"Usage totals by ticket, day and project","covers":["REQ-3","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Report the three PRs by ticket
# plan: {"id":"SC-3.1","kind":"cli","name":"Report the three PRs by ticket","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by ticket $d"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.groups[0].key","op":"equals","value":"HONEY-901"},{"subject":"json","path":"$.groups[0].sessions","op":"equals","value":3},{"subject":"json","path":"$.groups[0].prs","op":"equals","value":["#41","claude/honey-901-rounding-docs"]},{"subject":"json","path":"$.groups[0].tokens","op":"equals","value":{"input":43,"output":630,"cache_read":4100,"cache_write":600}},{"subject":"json","path":"$.groups[0].ci_minutes","op":"equals","value":14},{"subject":"json","path":"$.groups[0].unknown","op":"equals","value":["CI minutes for claude/honey-901-rounding-docs"]},{"subject":"json","path":"$.groups[1].key","op":"equals","value":"HONEY-902"},{"subject":"json","path":"$.groups[0].ci_partial","op":"equals","value":true},{"subject":"json","path":"$.groups[1].tokens_partial","op":"equals","value":true},{"subject":"json","path":"$.total.sessions","op":"equals","value":4}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by ticket $d'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.groups[0].key' equals '"HONEY-901"'
	ps_expect json '.groups[0].sessions' equals '3'
	ps_expect json '.groups[0].prs' equals '["#41","claude/honey-901-rounding-docs"]'
	ps_expect json '.groups[0].tokens' equals '{"input":43,"output":630,"cache_read":4100,"cache_write":600}'
	ps_expect json '.groups[0].ci_minutes' equals '14'
	ps_expect json '.groups[0].unknown' equals '["CI minutes for claude/honey-901-rounding-docs"]'
	ps_expect json '.groups[1].key' equals '"HONEY-902"'
	ps_expect json '.groups[0].ci_partial' equals 'true'
	ps_expect json '.groups[1].tokens_partial' equals 'true'
	ps_expect json '.total.sessions' equals '4'
}

# step: SC-3.2 Report them by day in Chicago time
# plan: {"id":"SC-3.2","kind":"cli","name":"Report them by day in Chicago time","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by day --tz America/Chicago $d"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.groups[0].key","op":"equals","value":"2026-12-09"},{"subject":"json","path":"$.groups[1].key","op":"equals","value":"2026-12-10"},{"subject":"json","path":"$.groups[1].sessions","op":"equals","value":2},{"subject":"json","path":"$.groups[2].key","op":"equals","value":"2026-12-12"},{"subject":"json","path":"$.groups[1].ci_minutes","op":"exists","not":true},{"subject":"json","path":"$.groups[3]","op":"exists","not":true}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by day --tz America/Chicago $d'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.groups[0].key' equals '"2026-12-09"'
	ps_expect json '.groups[1].key' equals '"2026-12-10"'
	ps_expect json '.groups[1].sessions' equals '2'
	ps_expect json '.groups[2].key' equals '"2026-12-12"'
	ps_expect --not json '.groups[1].ci_minutes' exists
	ps_expect --not json '.groups[3]' exists
}

# step: SC-3.3 Report them by project
# plan: {"id":"SC-3.3","kind":"cli","name":"Report them by project","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by project $d"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.groups[0].key","op":"equals","value":"shop"},{"subject":"json","path":"$.groups[0].sessions","op":"equals","value":4},{"subject":"json","path":"$.groups[0].calls","op":"equals","value":7},{"subject":"json","path":"$.groups[0].ci_minutes","op":"equals","value":14},{"subject":"json","path":"$.groups[1]","op":"exists","not":true}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && sh examples/token-tracker/fixtures/collect.sh $d && proofstack --json usage report --by project $d'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.groups[0].key' equals '"shop"'
	ps_expect json '.groups[0].sessions' equals '4'
	ps_expect json '.groups[0].calls' equals '7'
	ps_expect json '.groups[0].ci_minutes' equals '14'
	ps_expect --not json '.groups[1]' exists
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

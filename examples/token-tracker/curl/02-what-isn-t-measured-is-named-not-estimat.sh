#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 What isn't measured is named, not estimated
# plan: {"id":"SC-2","title":"What isn't measured is named, not estimated","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Collect a session whose log lacks one reply's token count
# plan: {"id":"SC-2.1","kind":"cli","name":"Collect a session whose log lacks one reply's token count","cli":{"command":"sh","args":["-c","proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-902-tax-label"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.usage.sessions[0].calls","op":"equals","value":2},{"subject":"json","path":"$.usage.sessions[0].measured","op":"equals","value":false},{"subject":"json","path":"$.usage.tokens","op":"equals","value":{"input":1,"output":10,"cache_read":100,"cache_write":0}},{"subject":"json","path":"$.usage.unknown[0]","op":"equals","value":"tokens for some model calls in session s-tax: its log has no usage block for them"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-902-tax-label'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.usage.sessions[0].calls' equals '2'
	ps_expect json '.usage.sessions[0].measured' equals 'false'
	ps_expect json '.usage.tokens' equals '{"input":1,"output":10,"cache_read":100,"cache_write":0}'
	ps_expect json '.usage.unknown[0]' equals '"tokens for some model calls in session s-tax: its log has no usage block for them"'
}

# step: SC-2.2 Collect a branch with no logs
# plan: {"id":"SC-2.2","kind":"cli","name":"Collect a branch with no logs","cli":{"command":"sh","args":["-c","proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-903-no-logs"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.usage.sessions","op":"equals","value":[]},{"subject":"json","path":"$.usage.tokens","op":"exists","not":true},{"subject":"json","path":"$.usage.models","op":"exists","not":true},{"subject":"json","path":"$.usage.unknown[0]","op":"equals","value":"model usage: no agent session logs for branch claude/honey-903-no-logs under examples/token-tracker/fixtures/logs"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json usage collect --logs examples/token-tracker/fixtures/logs --project shop -o - --cwd any --branch claude/honey-903-no-logs'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.usage.sessions' equals '[]'
	ps_expect --not json '.usage.tokens' exists
	ps_expect --not json '.usage.models' exists
	ps_expect json '.usage.unknown[0]' equals '"model usage: no agent session logs for branch claude/honey-903-no-logs under examples/token-tracker/fixtures/logs"'
}

# step: SC-2.3 The PR description lines say what is unknown
# plan: {"id":"SC-2.3","kind":"cli","name":"The PR description lines say what is unknown","cli":{"command":"sh","args":["-c","proofstack usage collect --logs examples/token-tracker/fixtures/logs --cwd any --branch claude/honey-903-no-logs -o -"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"- **Unknown:** model usage: no agent session logs for branch claude/honey-903-no-logs"},{"subject":"stdout","op":"contains","value":"nothing is estimated"},{"subject":"stdout","op":"contains","value":"Tokens in all","not":true}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack usage collect --logs examples/token-tracker/fixtures/logs --cwd any --branch claude/honey-903-no-logs -o -'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"- **Unknown:** model usage: no agent session logs for branch claude/honey-903-no-logs"'
	ps_expect stdout '' contains '"nothing is estimated"'
	ps_expect --not stdout '' contains '"Tokens in all"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

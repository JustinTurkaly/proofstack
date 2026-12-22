#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A plan with mistakes, and a machine that can't join calls
# plan: {"id":"SC-4","title":"A plan with mistakes, and a machine that can't join calls","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Validate a plan with four mistakes
# plan: {"id":"SC-4.1","kind":"cli","name":"Validate a plan with four mistakes","cli":{"command":"sh","args":["-c","proofstack validate examples/call-steps/fixtures/bad.json 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"doesn't say how to join the call"},{"subject":"stdout","op":"contains","value":"must be from 200 to 4000 Hz, in tens"},{"subject":"stdout","op":"contains","value":"which only a livekit client does"},{"subject":"stdout","op":"contains","value":"cuts a call"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack validate examples/call-steps/fixtures/bad.json 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"doesn'\''t say how to join the call"'
	ps_expect stdout '' contains '"must be from 200 to 4000 Hz, in tens"'
	ps_expect stdout '' contains '"which only a livekit client does"'
	ps_expect stdout '' contains '"cuts a call"'
}

# step: SC-4.2 Run a call step with nothing that can join calls
# plan: {"id":"SC-4.2","kind":"cli","name":"Run a call step with nothing that can join calls","cli":{"command":"sh","args":["-c","mkdir -p /tmp/nocall && for t in proofstack bash curl jq sh env cat mktemp dirname date rm grep sed tr awk printf sleep head; do ln -sf \"$(command -v $t)\" /tmp/nocall/ 2>/dev/null; done; PATH=/tmp/nocall proofstack run -o /tmp/call-none.json /tmp/call-failing >/dev/null 2>&1; jq '.scenarios[0].steps[0] | {status, error}' /tmp/call-none.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"errored"},{"subject":"json","path":"$.error","op":"contains","value":"needs the program prooflive-livekit on PATH"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'mkdir -p /tmp/nocall && for t in proofstack bash curl jq sh env cat mktemp dirname date rm grep sed tr awk printf sleep head; do ln -sf "$(command -v $t)" /tmp/nocall/ 2>/dev/null; done; PATH=/tmp/nocall proofstack run -o /tmp/call-none.json /tmp/call-failing >/dev/null 2>&1; jq '\''.scenarios[0].steps[0] | {status, error}'\'' /tmp/call-none.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"errored"'
	ps_expect json '.error' contains '"needs the program prooflive-livekit on PATH"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

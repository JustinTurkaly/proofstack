#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A call that goes wrong says how
# plan: {"id":"SC-3","title":"A call that goes wrong says how","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run a plan whose call steps all fail
# plan: {"id":"SC-3.1","kind":"cli","name":"Run a plan whose call steps all fail","cli":{"command":"sh","args":["-c","rm -rf /tmp/call-failing && cp -r examples/call-steps/fixtures/failing /tmp/call-failing && mkdir -p out && proofstack run -o /tmp/call-failing.json --html out/evidence-call-failing.html /tmp/call-failing >&2; code=$?; jq --argjson code $code '{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub(\"F-\"; \"f\") | sub(\"[.]\"; \"_\")), value: {status, error, expects, heard: [.live.messages[]? | select(.event == \"heard\") | .client]}}] | from_entries)}' /tmp/call-failing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.s.f1_2.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f1_2.expects[0].status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.f1_2.expects[1].status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f1_2.heard","op":"equals","value":["ben"]},{"subject":"json","path":"$.s.f3_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f2_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f2_1.error","op":"contains","value":"the server refused eve's connection: unauthorized"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/call-failing && cp -r examples/call-steps/fixtures/failing /tmp/call-failing && mkdir -p out && proofstack run -o /tmp/call-failing.json --html out/evidence-call-failing.html /tmp/call-failing >&2; code=$?; jq --argjson code $code '\''{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub("F-"; "f") | sub("[.]"; "_")), value: {status, error, expects, heard: [.live.messages[]? | select(.event == "heard") | .client]}}] | from_entries)}'\'' /tmp/call-failing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.s.f1_2.status' equals '"failed"'
	ps_expect json '.s.f1_2.expects[0].status' equals '"passed"'
	ps_expect json '.s.f1_2.expects[1].status' equals '"failed"'
	ps_expect json '.s.f1_2.heard' equals '["ben"]'
	ps_expect json '.s.f3_1.status' equals '"failed"'
	ps_expect json '.s.f2_1.status' equals '"failed"'
	ps_expect json '.s.f2_1.error' contains '"the server refused eve'\''s connection: unauthorized"'
}

# step: SC-3.2 The page shows each side, and what needs a person
# plan: {"id":"SC-3.2","kind":"cli","name":"The page shows each side, and what needs a person","cli":{"command":"sh","args":["-c","grep -c 'still needs a person to listen' out/evidence-call-failing.html; grep -o 'heard ana' out/evidence-call-failing.html | head -1; grep -o '440 Hz tone' out/evidence-call-failing.html | head -1; ! grep -q \"$PROOFSTACK_VAR_call_secret\" out/evidence-call-failing.html /tmp/call-failing.json && echo no secret"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"heard ana"},{"subject":"stdout","op":"contains","value":"440 Hz tone"},{"subject":"stdout","op":"contains","value":"no secret"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -c '\''still needs a person to listen'\'' out/evidence-call-failing.html; grep -o '\''heard ana'\'' out/evidence-call-failing.html | head -1; grep -o '\''440 Hz tone'\'' out/evidence-call-failing.html | head -1; ! grep -q "$PROOFSTACK_VAR_call_secret" out/evidence-call-failing.html /tmp/call-failing.json && echo no secret'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"heard ana"'
	ps_expect stdout '' contains '"440 Hz tone"'
	ps_expect stdout '' contains '"no secret"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

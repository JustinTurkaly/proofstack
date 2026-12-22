#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A broken limit fails with the number beside it
# plan: {"id":"SC-4","title":"A broken limit fails with the number beside it","covers":["REQ-2","REQ-5","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run a plan whose speed steps all fail
# plan: {"id":"SC-4.1","kind":"cli","name":"Run a plan whose speed steps all fail","cli":{"command":"sh","args":["-c","rm -rf /tmp/speed-failing && cp -r examples/speed-steps/fixtures/failing /tmp/speed-failing && mkdir -p out && proofstack run -o /tmp/speed-failing.json --html out/evidence-speed-failing.html /tmp/speed-failing >&2; code=$?; jq --argjson code $code '{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub(\"F-\"; \"f\") | sub(\"[.]\"; \"_\")), value: {status, error, expects, speed}}] | from_entries)}' /tmp/speed-failing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.s.f1_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f1_1.expects[0].expected","op":"equals","value":10},{"subject":"json","path":"$.s.f1_1.expects[0].actual","op":"at_least","value":30},{"subject":"json","path":"$.s.f2_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f2_1.error","op":"contains","value":"15 of 60 samples failed, first with: the server answered 503"},{"subject":"json","path":"$.s.f2_1.expects[0].status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.f3_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f3_1.error","op":"contains","value":"exited before it was ready, saying: no config file"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/speed-failing && cp -r examples/speed-steps/fixtures/failing /tmp/speed-failing && mkdir -p out && proofstack run -o /tmp/speed-failing.json --html out/evidence-speed-failing.html /tmp/speed-failing >&2; code=$?; jq --argjson code $code '\''{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub("F-"; "f") | sub("[.]"; "_")), value: {status, error, expects, speed}}] | from_entries)}'\'' /tmp/speed-failing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.s.f1_1.status' equals '"failed"'
	ps_expect json '.s.f1_1.expects[0].expected' equals '10'
	ps_expect json '.s.f1_1.expects[0].actual' at_least '30'
	ps_expect json '.s.f2_1.status' equals '"failed"'
	ps_expect json '.s.f2_1.error' contains '"15 of 60 samples failed, first with: the server answered 503"'
	ps_expect json '.s.f2_1.expects[0].status' equals '"passed"'
	ps_expect json '.s.f3_1.status' equals '"failed"'
	ps_expect json '.s.f3_1.error' contains '"exited before it was ready, saying: no config file"'
}

# step: SC-4.2 The page shows the limit, the number and a busy round
# plan: {"id":"SC-4.2","kind":"cli","name":"The page shows the limit, the number and a busy round","cli":{"command":"sh","args":["-c","grep -o 'SPEED</span> GET .*/slow, 3 rounds of 20 samples' out/evidence-speed-failing.html; grep -c 'at most 10 ms' out/evidence-speed-failing.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"/slow, 3 rounds of 20 samples"},{"subject":"stdout","op":"contains","value":"1"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -o '\''SPEED</span> GET .*/slow, 3 rounds of 20 samples'\'' out/evidence-speed-failing.html; grep -c '\''at most 10 ms'\'' out/evidence-speed-failing.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"/slow, 3 rounds of 20 samples"'
	ps_expect stdout '' contains '"1"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

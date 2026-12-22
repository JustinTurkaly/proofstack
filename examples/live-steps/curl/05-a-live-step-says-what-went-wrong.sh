#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 A live step says what went wrong
# plan: {"id":"SC-5","title":"A live step says what went wrong","covers":["REQ-3","REQ-6","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Run a plan whose live steps all fail
# plan: {"id":"SC-5.1","kind":"cli","name":"Run a plan whose live steps all fail","cli":{"command":"sh","args":["-c","rm -rf /tmp/live-failing && cp -r examples/live-steps/fixtures/failing /tmp/live-failing && mkdir -p out && proofstack run -o /tmp/live-failing.json --html out/evidence-live-failing.html /tmp/live-failing >&2; code=$?; jq --argjson code $code '{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub(\"F-\"; \"f\") | sub(\"[.]\"; \"_\")), value: {status, error, expects}}] | from_entries)}' /tmp/live-failing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.s.f1_2.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f1_2.expects[0].message","op":"contains","value":"too early to follow number 1"},{"subject":"json","path":"$.s.f1_2.expects[0].actual","op":"equals","value":[{"payload.data.text":"first"},{"payload.data.text":"second"}]},{"subject":"json","path":"$.s.f2_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f2_1.error","op":"contains","value":"the server refused eve's connection with 403"},{"subject":"json","path":"$.s.f3_1.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.f3_1.error","op":"contains","value":"the server closed dot's connection with code 1008: removed from the chat"},{"subject":"json","path":"$.s.f4_1.error","op":"contains","value":"ana's channel room:shed crashed on the server"},{"subject":"json","path":"$.s.f5_1.status","op":"equals","value":"errored"},{"subject":"json","path":"$.s.f5_1.error","op":"contains","value":"ana could not connect"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/live-failing && cp -r examples/live-steps/fixtures/failing /tmp/live-failing && mkdir -p out && proofstack run -o /tmp/live-failing.json --html out/evidence-live-failing.html /tmp/live-failing >&2; code=$?; jq --argjson code $code '\''{code: $code, s: ([.scenarios[].steps[] | {key: (.id | sub("F-"; "f") | sub("[.]"; "_")), value: {status, error, expects}}] | from_entries)}'\'' /tmp/live-failing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.s.f1_2.status' equals '"failed"'
	ps_expect json '.s.f1_2.expects[0].message' contains '"too early to follow number 1"'
	ps_expect json '.s.f1_2.expects[0].actual' equals '[{"payload.data.text":"first"},{"payload.data.text":"second"}]'
	ps_expect json '.s.f2_1.status' equals '"failed"'
	ps_expect json '.s.f2_1.error' contains '"the server refused eve'\''s connection with 403"'
	ps_expect json '.s.f3_1.status' equals '"failed"'
	ps_expect json '.s.f3_1.error' contains '"the server closed dot'\''s connection with code 1008: removed from the chat"'
	ps_expect json '.s.f4_1.error' contains '"ana'\''s channel room:shed crashed on the server"'
	ps_expect json '.s.f5_1.status' equals '"errored"'
	ps_expect json '.s.f5_1.error' contains '"ana could not connect"'
}

# step: SC-5.2 The evidence page has a lane for each client and hides the key
# plan: {"id":"SC-5.2","kind":"cli","name":"The evidence page has a lane for each client and hides the key","cli":{"command":"sh","args":["-c","grep -c \"$PROOFSTACK_VAR_chat_key\" out/evidence-live-failing.html /tmp/live-failing.json; grep -o 'class=\"lvh\" style=\"grid-column:3\">ben<' out/evidence-live-failing.html; grep -o 'came at row 3, too early' /tmp/live-failing.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"out/evidence-live-failing.html:0"},{"subject":"stdout","op":"contains","value":"/tmp/live-failing.json:0"},{"subject":"stdout","op":"contains","value":">ben<"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -c "$PROOFSTACK_VAR_chat_key" out/evidence-live-failing.html /tmp/live-failing.json; grep -o '\''class="lvh" style="grid-column:3">ben<'\'' out/evidence-live-failing.html; grep -o '\''came at row 3, too early'\'' /tmp/live-failing.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"out/evidence-live-failing.html:0"'
	ps_expect stdout '' contains '"/tmp/live-failing.json:0"'
	ps_expect stdout '' contains '">ben<"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

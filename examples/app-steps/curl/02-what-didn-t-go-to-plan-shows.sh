#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 What didn't go to plan shows
# plan: {"id":"SC-2","title":"What didn't go to plan shows","covers":["REQ-2","REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Read results with a missed press, a stopped test and a test that never ran
# plan: {"id":"SC-2.1","kind":"cli","name":"Read results with a missed press, a stopped test and a test that never ran","cli":{"command":"sh","args":["-c","proofstack run -o /tmp/app-failed.json --html out/evidence-app-failed.html examples/app-steps/fixtures/failed >&2; code=$?; jq --argjson code $code '{code: $code, status, commit, recordings, s: ([.scenarios[].steps[] | {key: (.id | sub(\"T-\"; \"t\") | sub(\"[.]\"; \"_\")), value: {status, error, expects, pictures: (.attachments | length)}}] | from_entries)}' /tmp/app-failed.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.s.t1_1.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.t1_2.status","op":"equals","value":"failed"},{"subject":"json","path":"$.s.t1_2.expects[0].expected","op":"equals","value":"3"},{"subject":"json","path":"$.s.t1_2.expects[0].actual","op":"equals","value":"2"},{"subject":"json","path":"$.s.t1_2.expects[1].message","op":"contains","value":"never saw this"},{"subject":"json","path":"$.s.t1_3.expects[1].name","op":"equals","value":"Count after reset"},{"subject":"json","path":"$.s.t1_3.expects[1].expected","op":"equals","value":"0"},{"subject":"json","path":"$.s.t1_3.expects[1].actual","op":"equals","value":"2"},{"subject":"json","path":"$.s.t1_3.pictures","op":"equals","value":1},{"subject":"json","path":"$.s.t2_1.status","op":"equals","value":"errored"},{"subject":"json","path":"$.s.t2_1.error","op":"contains","value":"this step was not run"},{"subject":"json","path":"$.s.t2_2.status","op":"equals","value":"skipped"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack run -o /tmp/app-failed.json --html out/evidence-app-failed.html examples/app-steps/fixtures/failed >&2; code=$?; jq --argjson code $code '\''{code: $code, status, commit, recordings, s: ([.scenarios[].steps[] | {key: (.id | sub("T-"; "t") | sub("[.]"; "_")), value: {status, error, expects, pictures: (.attachments | length)}}] | from_entries)}'\'' /tmp/app-failed.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.s.t1_1.status' equals '"passed"'
	ps_expect json '.s.t1_2.status' equals '"failed"'
	ps_expect json '.s.t1_2.expects[0].expected' equals '"3"'
	ps_expect json '.s.t1_2.expects[0].actual' equals '"2"'
	ps_expect json '.s.t1_2.expects[1].message' contains '"never saw this"'
	ps_expect json '.s.t1_3.expects[1].name' equals '"Count after reset"'
	ps_expect json '.s.t1_3.expects[1].expected' equals '"0"'
	ps_expect json '.s.t1_3.expects[1].actual' equals '"2"'
	ps_expect json '.s.t1_3.pictures' equals '1'
	ps_expect json '.s.t2_1.status' equals '"errored"'
	ps_expect json '.s.t2_1.error' contains '"this step was not run"'
	ps_expect json '.s.t2_2.status' equals '"skipped"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

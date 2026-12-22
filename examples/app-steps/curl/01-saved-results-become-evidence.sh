#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Saved results become evidence
# plan: {"id":"SC-1","title":"Saved results become evidence","covers":["REQ-1","REQ-2","REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Read the results of two tests that passed
# plan: {"id":"SC-1.1","kind":"cli","name":"Read the results of two tests that passed","cli":{"command":"sh","args":["-c","mkdir -p out; proofstack run -o /tmp/app-passed.json --html out/evidence-app-passed.html examples/app-steps/fixtures/passed >&2; code=$?; jq --argjson code $code '{code: $code, status, commit, recordings, s: ([.scenarios[].steps[] | {key: (.id | sub(\"T-\"; \"t\") | sub(\"[.]\"; \"_\")), value: {status, error, expects, pictures: (.attachments | length)}}] | from_entries)}' /tmp/app-passed.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.commit","op":"equals","value":"3290000000000000000000000000000000000000"},{"subject":"json","path":"$.s.t1_2.expects[0].expected","op":"equals","value":"3"},{"subject":"json","path":"$.s.t1_2.expects[0].actual","op":"equals","value":"3"},{"subject":"json","path":"$.s.t1_1.expects[1].actual","op":"equals","value":false},{"subject":"json","path":"$.s.t2_2.status","op":"equals","value":"passed"},{"subject":"json","path":"$.s.t2_2.pictures","op":"equals","value":1},{"subject":"json","path":"$.recordings[0].scenario","op":"equals","value":"T-1"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'mkdir -p out; proofstack run -o /tmp/app-passed.json --html out/evidence-app-passed.html examples/app-steps/fixtures/passed >&2; code=$?; jq --argjson code $code '\''{code: $code, status, commit, recordings, s: ([.scenarios[].steps[] | {key: (.id | sub("T-"; "t") | sub("[.]"; "_")), value: {status, error, expects, pictures: (.attachments | length)}}] | from_entries)}'\'' /tmp/app-passed.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.commit' equals '"3290000000000000000000000000000000000000"'
	ps_expect json '.s.t1_2.expects[0].expected' equals '"3"'
	ps_expect json '.s.t1_2.expects[0].actual' equals '"3"'
	ps_expect json '.s.t1_1.expects[1].actual' equals 'false'
	ps_expect json '.s.t2_2.status' equals '"passed"'
	ps_expect json '.s.t2_2.pictures' equals '1'
	ps_expect json '.recordings[0].scenario' equals '"T-1"'
}

# step: SC-1.2 The page holds a picture for each step and the recording
# plan: {"id":"SC-1.2","kind":"cli","name":"The page holds a picture for each step and the recording","cli":{"command":"sh","args":["-c","jq -n --argjson pictures $(grep -o 'src=\"data:image/png' out/evidence-app-passed.html | wc -l) --argjson videos $(grep -o '<video src=\"data:video/mp4' out/evidence-app-passed.html | wc -l) '{pictures: $pictures, videos: $videos}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.pictures","op":"equals","value":5},{"subject":"json","path":"$.videos","op":"equals","value":1}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -n --argjson pictures $(grep -o '\''src="data:image/png'\'' out/evidence-app-passed.html | wc -l) --argjson videos $(grep -o '\''<video src="data:video/mp4'\'' out/evidence-app-passed.html | wc -l) '\''{pictures: $pictures, videos: $videos}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.pictures' equals '5'
	ps_expect json '.videos' equals '1'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 One command brings up what the plan requires
# plan: {"id":"SC-1","title":"One command brings up what the plan requires","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Count the notes
# plan: {"id":"SC-1.1","kind":"http","name":"Count the notes","covers":["REQ-1","REQ-2","REQ-3"],"request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":2}]}
step_1() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '2'
}

# step: SC-1.2 Check the api's status
# plan: {"id":"SC-1.2","kind":"http","name":"Check the api's status","covers":["REQ-1","REQ-2","REQ-3"],"request":{"method":"GET","url":"{{api_url}}/status"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"text","op":"contains","value":"db ok, prices mock"}]}
step_2() {
	ps_request 'GET' '{{api_url}}/status'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect text '' contains '"db ok, prices mock"'
}

# step: SC-1.3 Ensure the same environment again
# plan: {"id":"SC-1.3","kind":"cli","name":"Ensure the same environment again","covers":["REQ-1","REQ-2","REQ-3"],"cli":{"command":"sh","args":["-c","envstack --json ensure --file examples/envstack-ensure/stack/envstack.yaml --requires '{\"stack\":\"notes\",\"under_test\":[\"api\"],\"dataset\":\"two\"}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.started","op":"equals","value":false},{"subject":"json","path":"$.why","op":"contains","value":"already up in this shape"},{"subject":"json","path":"$.data","op":"equals","value":"reset"},{"subject":"json","path":"$.dataset","op":"equals","value":"two"},{"subject":"json","path":"$.vars.api_url","op":"starts_with","value":"http://127.0.0.1:"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack --json ensure --file examples/envstack-ensure/stack/envstack.yaml --requires '\''{"stack":"notes","under_test":["api"],"dataset":"two"}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.started' equals 'false'
	ps_expect json '.why' contains '"already up in this shape"'
	ps_expect json '.data' equals '"reset"'
	ps_expect json '.dataset' equals '"two"'
	ps_expect json '.vars.api_url' starts_with '"http://127.0.0.1:"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

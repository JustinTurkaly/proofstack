#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A scenario that runs prices for real gets its own environment
# plan: {"id":"SC-3","title":"A scenario that runs prices for real gets its own environment","covers":["REQ-6"],"requires":{"modes":{"prices":"real"}},"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Check the api's status
# plan: {"id":"SC-3.1","kind":"http","name":"Check the api's status","covers":["REQ-6"],"request":{"method":"GET","url":"{{api_url}}/status"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"text","op":"contains","value":"db ok, prices real"}]}
step_1() {
	ps_request 'GET' '{{api_url}}/status'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect text '' contains '"db ok, prices real"'
}

# step: SC-3.2 Count the notes
# plan: {"id":"SC-3.2","kind":"http","name":"Count the notes","covers":["REQ-6"],"request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":2}]}
step_2() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '2'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

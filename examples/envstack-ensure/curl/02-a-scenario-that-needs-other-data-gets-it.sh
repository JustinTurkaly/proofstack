#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A scenario that needs other data gets it loaded first
# plan: {"id":"SC-2","title":"A scenario that needs other data gets it loaded first","covers":["REQ-6"],"requires":{"dataset":"five"},"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Count the notes
# plan: {"id":"SC-2.1","kind":"http","name":"Count the notes","covers":["REQ-6"],"request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":5}]}
step_1() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '5'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

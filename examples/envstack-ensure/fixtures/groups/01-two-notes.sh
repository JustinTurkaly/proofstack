#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: G-1 Two notes
# plan: {"id":"G-1","title":"Two notes","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: G-1.1 Count the notes
# plan: {"id":"G-1.1","kind":"http","name":"Count the notes","request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":2}]}
step_1() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '2'
}

ps_run step_1 'G-1.1' 0 0 || exit 1

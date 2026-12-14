#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: E-1 The database stops during the run
# plan: {"id":"E-1","title":"The database stops during the run","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: E-1.1 Count the notes
# plan: {"id":"E-1.1","kind":"http","name":"Count the notes","request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":2}]}
step_1() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '2'
}

# step: E-1.2 Stop the database mid-run
# plan: {"id":"E-1.2","kind":"cli","name":"Stop the database mid-run","cli":{"command":"sh","args":["-c","docker stop $(docker ps -q --filter label=com.docker.compose.project=notes-evidence --filter label=com.docker.compose.service=db)"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker stop $(docker ps -q --filter label=com.docker.compose.project=notes-evidence --filter label=com.docker.compose.service=db)'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'E-1.1' 0 0 || exit 1
ps_run step_2 'E-1.2' 0 0 || exit 1

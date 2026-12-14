#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A seed step makes a note the next steps use
# plan: {"id":"SC-1","title":"A seed step makes a note the next steps use","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Make one note
# plan: {"id":"SC-1.1","kind":"seed","name":"Make one note","covers":["REQ-1","REQ-2"],"seed":{"factory":"note","set":[{"name":"title","value":"Seeded by Proofstack"}],"as":"note"}}
step_1() {
	echo "a seed step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.2 Count the notes
# plan: {"id":"SC-1.2","kind":"http","name":"Count the notes","covers":["REQ-1","REQ-2"],"request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":3}]}
step_2() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '3'
}

# step: SC-1.3 The seeded note is stored
# plan: {"id":"SC-1.3","kind":"sql","name":"The seeded note is stored","covers":["REQ-1","REQ-2"],"sql":{"connection":"db","query":"select title from notes where id = $1::uuid","params":["{{note_id}}"]},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"title","op":"equals","value":"Seeded by Proofstack"}]}
step_3() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

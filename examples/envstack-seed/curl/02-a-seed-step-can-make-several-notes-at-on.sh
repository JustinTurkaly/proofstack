#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A seed step can make several notes at once
# plan: {"id":"SC-2","title":"A seed step can make several notes at once","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Make two notes
# plan: {"id":"SC-2.1","kind":"seed","name":"Make two notes","covers":["REQ-1","REQ-2"],"seed":{"factory":"note","count":2,"as":"pair"}}
step_1() {
	echo "a seed step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.2 Both notes are stored
# plan: {"id":"SC-2.2","kind":"sql","name":"Both notes are stored","covers":["REQ-1","REQ-2"],"sql":{"connection":"db","query":"select count(*)::int as n, $3::uuid = $1::uuid as first_unnumbered\nfrom notes\nwhere id in ($1::uuid, $2::uuid)","params":["{{pair_1_id}}","{{pair_2_id}}","{{pair_id}}"]},"expect":[{"subject":"row","row":0,"column":"n","op":"equals","value":2},{"subject":"row","row":0,"column":"first_unnumbered","op":"equals","value":true}]}
step_2() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: SC-2.3 Count the notes again
# plan: {"id":"SC-2.3","kind":"http","name":"Count the notes again","covers":["REQ-1","REQ-2"],"request":{"method":"GET","url":"{{api_url}}/notes"},"expect":[{"subject":"status","op":"equals","value":200},{"subject":"json","path":"$.count","op":"equals","value":5}]}
step_3() {
	ps_request 'GET' '{{api_url}}/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect status '' equals '200'
	ps_expect json '.count' equals '5'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

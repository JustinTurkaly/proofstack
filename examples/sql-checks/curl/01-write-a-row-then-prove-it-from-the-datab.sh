#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Write a row, then prove it from the database
# plan: {"id":"SC-1","title":"Write a row, then prove it from the database","covers":["REQ-2","REQ-3","REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Make the notes table
# plan: {"id":"SC-1.1","kind":"sql","name":"Make the notes table","sql":{"connection":"db","query":"create table if not exists proofstack_notes (id serial primary key, body text not null)","write":true},"expect":[{"subject":"row_count","op":"equals","value":0}]}
step_1() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.2 Save a note and keep its id
# plan: {"id":"SC-1.2","kind":"sql","name":"Save a note and keep its id","sql":{"connection":"db","query":"insert into proofstack_notes (body) values ($1) returning id, body","params":["{{note}}"],"write":true},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"id","op":"greater_than","value":0}],"capture":[{"name":"note_id","subject":"row","row":0,"column":"id"}]}
step_2() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.3 Read the note back by its id
# plan: {"id":"SC-1.3","kind":"sql","name":"Read the note back by its id","sql":{"connection":"db","query":"select id, body from proofstack_notes where id::text = $1","params":["{{note_id}}"]},"expect":[{"subject":"row_count","op":"equals","value":1},{"subject":"row","row":0,"column":"body","op":"equals","value":"hello from proofstack"},{"subject":"column","column":"body","op":"count","value":1}]}
step_3() {
	echo "a sql step runs only under proofstack run" >&2
	return 1
}

# step: SC-1.4 Hand the captured id to a command
# plan: {"id":"SC-1.4","kind":"cli","name":"Hand the captured id to a command","cli":{"command":"sh","args":["-c","echo \"note $NOTE_ID\""],"env":[{"name":"NOTE_ID","value":"{{note_id}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"matches","value":"^note [0-9]+"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'echo "note $NOTE_ID"' \
		--env 'NOTE_ID={{note_id}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' matches '"^note [0-9]+"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

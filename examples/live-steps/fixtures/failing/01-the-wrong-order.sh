#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: F-1 The wrong order
# plan: {"id":"F-1","title":"The wrong order","steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: F-1.1 Ana and Ben join
# plan: {"id":"F-1.1","kind":"live","name":"Ana and Ben join","live":{"actions":[{"do":"open","client":"ana","url":"{{base_url}}/ws","query":[{"name":"name","value":"ana"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"ana","payload":{"join":"shed"}},{"do":"open","client":"ben","url":"{{base_url}}/ws","query":[{"name":"name","value":"ben"},{"name":"key","value":"{{chat_key}}"}]},{"do":"send","client":"ben","payload":{"join":"shed"}}]},"expect":[{"subject":"rows","op":"exists","where":{"client":"ana","payload.type":"welcome"}},{"subject":"rows","op":"exists","where":{"client":"ben","payload.type":"welcome"}}]}
step_1() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

# step: F-1.2 Ana says two things, and the check has them the wrong way round
# plan: {"id":"F-1.2","kind":"live","name":"Ana says two things, and the check has them the wrong way round","live":{"actions":[{"do":"send","client":"ana","payload":{"say":"first"}},{"do":"send","client":"ana","payload":{"say":"second"}}],"timeout_ms":400},"expect":[{"subject":"rows","op":"in_order","value":[{"payload.data.text":"second"},{"payload.data.text":"first"}],"where":{"client":"ben"}}]}
step_2() {
	echo "a live step runs only under proofstack run" >&2
	return 1
}

ps_run step_1 'F-1.1' 0 0 || exit 1
ps_run step_2 'F-1.2' 0 0 || exit 1

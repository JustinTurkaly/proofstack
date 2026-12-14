#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A create that loses to another job still goes on
# plan: {"id":"SC-3","title":"A create that loses to another job still goes on","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Lose the create to another job
# plan: {"id":"SC-3.1","kind":"cli","name":"Lose the create to another job","cli":{"command":"tools/pages-project/test.sh","args":["race"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project race: ok"}]}
step_1() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'race'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project race: ok"'
}

# step: SC-3.2 Wait for the other job's project to show up
# plan: {"id":"SC-3.2","kind":"cli","name":"Wait for the other job's project to show up","cli":{"command":"tools/pages-project/test.sh","args":["slow"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project slow: ok"}]}
step_2() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'slow'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project slow: ok"'
}

# step: SC-3.3 Run two jobs at once against a new project
# plan: {"id":"SC-3.3","kind":"cli","name":"Run two jobs at once against a new project","cli":{"command":"tools/pages-project/test.sh","args":["together"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pages-project together: ok"}]}
step_3() {
	ps_cli 'tools/pages-project/test.sh' \
		--arg 'together'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pages-project together: ok"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

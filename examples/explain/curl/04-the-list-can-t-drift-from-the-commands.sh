#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The list can't drift from the commands
# plan: {"id":"SC-4","title":"The list can't drift from the commands","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run the explain unit tests
# plan: {"id":"SC-4.1","kind":"cli","name":"Run the explain unit tests","cli":{"command":"go","args":["test","-count=1","-run","Explain","./cmd/proofstack","./cmd/envstack","./internal/explain"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"ok  \tgithub.com/JustinTurkaly/proofstack/cmd/proofstack"},{"subject":"stdout","op":"contains","value":"ok  \tgithub.com/JustinTurkaly/proofstack/cmd/envstack"}]}
step_1() {
	ps_cli 'go' \
		--arg 'test' \
		--arg '-count=1' \
		--arg '-run' \
		--arg 'Explain' \
		--arg './cmd/proofstack' \
		--arg './cmd/envstack' \
		--arg './internal/explain'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"ok  \tgithub.com/JustinTurkaly/proofstack/cmd/proofstack"'
	ps_expect stdout '' contains '"ok  \tgithub.com/JustinTurkaly/proofstack/cmd/envstack"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

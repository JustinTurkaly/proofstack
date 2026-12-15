#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Refuse what can't be followed
# plan: {"id":"SC-5","title":"Refuse what can't be followed","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Ask for a hop the chain doesn't have
# plan: {"id":"SC-5.1","kind":"cli","name":"Ask for a hop the chain doesn't have","cli":{"command":"proofstack","args":["--json","replay","show","--hop","9","/tmp/chain-run","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"no hop 9"},{"subject":"json","path":"$.error.fix","op":"contains","value":"--hop from 1 to"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'replay' \
		--arg 'show' \
		--arg '--hop' \
		--arg '9' \
		--arg '/tmp/chain-run' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"no hop 9"'
	ps_expect json '.error.fix' contains '"--hop from 1 to"'
}

# step: SC-5.2 Give an entry pattern that matches nothing
# plan: {"id":"SC-5.2","kind":"cli","name":"Give an entry pattern that matches nothing","cli":{"command":"sh","args":["-c","rm -rf /tmp/chain-bad && cp -r examples/replay/chain/demo/curl /tmp/chain-bad && proofstack --json run --replay kitchen={{kitchen_dlv}} --replay-module github.com/JustinTurkaly/proofstack/examples/chaindemo --replay-entry 'kitchen=nothingByThisName' /tmp/chain-bad"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"matches \"nothingByThisName\""},{"subject":"json","path":"$.error.fix","op":"contains","value":"regular expression"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/chain-bad && cp -r examples/replay/chain/demo/curl /tmp/chain-bad && proofstack --json run --replay kitchen={{kitchen_dlv}} --replay-module github.com/JustinTurkaly/proofstack/examples/chaindemo --replay-entry '\''kitchen=nothingByThisName'\'' /tmp/chain-bad'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"matches \"nothingByThisName\""'
	ps_expect json '.error.fix' contains '"regular expression"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 CI runs the check on each PR
# plan: {"id":"SC-5","title":"CI runs the check on each PR","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the lock workflow
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the lock workflow","cli":{"command":"sh","args":["-c","grep -n -e 'pull_request_review' -e 'lock check --base' -e 'proofstack-lock' .github/workflows/lock.yml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"pull_request_review:"},{"subject":"stdout","op":"contains","value":"lock check --base FETCH_HEAD"},{"subject":"stdout","op":"contains","value":"<!-- proofstack-lock -->"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -n -e '\''pull_request_review'\'' -e '\''lock check --base'\'' -e '\''proofstack-lock'\'' .github/workflows/lock.yml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"pull_request_review:"'
	ps_expect stdout '' contains '"lock check --base FETCH_HEAD"'
	ps_expect stdout '' contains '"<!-- proofstack-lock -->"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

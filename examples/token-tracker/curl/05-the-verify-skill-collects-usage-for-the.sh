#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 The verify skill collects usage for the PR description
# plan: {"id":"SC-5","title":"The verify skill collects usage for the PR description","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the verify skill's usage lines
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the verify skill's usage lines","cli":{"command":"sh","args":["-c","grep -n -e 'usage collect' -e 'never estimate' agents/claude-code/skills/verify/SKILL.md"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"proofstack usage collect --pr"},{"subject":"stdout","op":"contains","value":"never estimate"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -n -e '\''usage collect'\'' -e '\''never estimate'\'' agents/claude-code/skills/verify/SKILL.md'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"proofstack usage collect --pr"'
	ps_expect stdout '' contains '"never estimate"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

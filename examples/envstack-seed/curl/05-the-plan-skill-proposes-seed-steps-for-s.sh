#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 The plan skill proposes seed steps for stored data
# plan: {"id":"SC-5","title":"The plan skill proposes seed steps for stored data","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the plan skill's guidance
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the plan skill's guidance","covers":["REQ-3"],"cli":{"command":"sh","args":["-c","f=agents/claude-code/skills/plan/SKILL.md; grep -q 'stored data' $f && grep -q '\"factory\"' $f && grep -q 'add a .sql. step' $f && echo seed then sql"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"seed then sql"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'f=agents/claude-code/skills/plan/SKILL.md; grep -q '\''stored data'\'' $f && grep -q '\''"factory"'\'' $f && grep -q '\''add a .sql. step'\'' $f && echo seed then sql'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"seed then sql"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

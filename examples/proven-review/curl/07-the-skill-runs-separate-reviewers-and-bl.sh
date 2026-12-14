#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-7 The skill runs separate reviewers and blocks the merge
# plan: {"id":"SC-7","title":"The skill runs separate reviewers and blocks the merge","covers":["REQ-1","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-7.1 Read the review skill
# plan: {"id":"SC-7.1","kind":"cli","name":"Read the review skill","cli":{"command":"sh","args":["-c","grep -c 'git worktree add' agents/claude-code/skills/review/SKILL.md; grep -o 'two or more reviewers' agents/claude-code/skills/review/SKILL.md | head -1; grep -o 'Block the merge while any kept finding is open' agents/claude-code/skills/review/SKILL.md; grep -c 'intent' agents/claude-code/skills/review/SKILL.md | awk '$1>0{print \"intent\"}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"2\ntwo or more reviewers\nBlock the merge while any kept finding is open\nintent\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -c '\''git worktree add'\'' agents/claude-code/skills/review/SKILL.md; grep -o '\''two or more reviewers'\'' agents/claude-code/skills/review/SKILL.md | head -1; grep -o '\''Block the merge while any kept finding is open'\'' agents/claude-code/skills/review/SKILL.md; grep -c '\''intent'\'' agents/claude-code/skills/review/SKILL.md | awk '\''$1>0{print "intent"}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"2\ntwo or more reviewers\nBlock the merge while any kept finding is open\nintent\n"'
}

ps_run step_1 'SC-7.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 stack-debug fixes the cause and stops at a cap
# plan: {"id":"SC-4","title":"stack-debug fixes the cause and stops at a cap","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Read the stack-debug skill
# plan: {"id":"SC-4.1","kind":"cli","name":"Read the stack-debug skill","cli":{"command":"bash","args":["-c","set -o pipefail; jq -nc --argjson report $(grep -cF \"envstack health --json\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson logs $(grep -cF \"envstack logs <part> --tail 200 --json\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson code $(grep -cF \"**The service's code:**\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson compose $(grep -cF \"**The repo's compose file:**\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson stackfile $(grep -cF \"**The stack file (\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson cap $(grep -cF \"Stop after 5 tries\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson summary $(grep -cF \"each fix you tried with what happened\" agents/claude-code/skills/stack-debug/SKILL.md) --argjson person $(grep -cF \"Stop at once and say exactly what's needed\" agents/claude-code/skills/stack-debug/SKILL.md) '{report: $report, logs: $logs, code: $code, compose: $compose, stackfile: $stackfile, cap: $cap, summary: $summary, person: $person}'"]},"expect":[{"subject":"json","path":"$.report","op":"at_least","value":1},{"subject":"json","path":"$.logs","op":"at_least","value":1},{"subject":"json","path":"$.code","op":"at_least","value":1},{"subject":"json","path":"$.compose","op":"at_least","value":1},{"subject":"json","path":"$.stackfile","op":"at_least","value":1},{"subject":"json","path":"$.cap","op":"at_least","value":1},{"subject":"json","path":"$.summary","op":"at_least","value":1},{"subject":"json","path":"$.person","op":"at_least","value":1}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -nc --argjson report $(grep -cF "envstack health --json" agents/claude-code/skills/stack-debug/SKILL.md) --argjson logs $(grep -cF "envstack logs <part> --tail 200 --json" agents/claude-code/skills/stack-debug/SKILL.md) --argjson code $(grep -cF "**The service'\''s code:**" agents/claude-code/skills/stack-debug/SKILL.md) --argjson compose $(grep -cF "**The repo'\''s compose file:**" agents/claude-code/skills/stack-debug/SKILL.md) --argjson stackfile $(grep -cF "**The stack file (" agents/claude-code/skills/stack-debug/SKILL.md) --argjson cap $(grep -cF "Stop after 5 tries" agents/claude-code/skills/stack-debug/SKILL.md) --argjson summary $(grep -cF "each fix you tried with what happened" agents/claude-code/skills/stack-debug/SKILL.md) --argjson person $(grep -cF "Stop at once and say exactly what'\''s needed" agents/claude-code/skills/stack-debug/SKILL.md) '\''{report: $report, logs: $logs, code: $code, compose: $compose, stackfile: $stackfile, cap: $cap, summary: $summary, person: $person}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.report' at_least '1'
	ps_expect json '.logs' at_least '1'
	ps_expect json '.code' at_least '1'
	ps_expect json '.compose' at_least '1'
	ps_expect json '.stackfile' at_least '1'
	ps_expect json '.cap' at_least '1'
	ps_expect json '.summary' at_least '1'
	ps_expect json '.person' at_least '1'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

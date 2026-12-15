#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The skill drafts with init and fixes only Envstack files
# plan: {"id":"SC-2","title":"The skill drafts with init and fixes only Envstack files","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Read the draft and fix steps
# plan: {"id":"SC-2.1","kind":"cli","name":"Read the draft and fix steps","cli":{"command":"bash","args":["-c","set -o pipefail; jq -nc --argjson doctor $(grep -cF \"envstack doctor --json\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson init $(grep -cF \"envstack init --json\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson lint $(grep -cF \"envstack lint --json\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson dry $(grep -cF \"envstack up --dry-run --json\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson up $(grep -cF \"envstack up --json\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson cap $(grep -cF \"Stop after 8 tries\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson code $(grep -cF \"**The repo's code or its own compose file:**\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson variable $(grep -cF \"**A variable only a person can set,**\" agents/claude-code/skills/stack-onboard/SKILL.md) '{doctor: $doctor, init: $init, lint: $lint, dry: $dry, up: $up, cap: $cap, code: $code, variable: $variable}'"]},"expect":[{"subject":"json","path":"$.doctor","op":"at_least","value":1},{"subject":"json","path":"$.init","op":"at_least","value":1},{"subject":"json","path":"$.lint","op":"at_least","value":1},{"subject":"json","path":"$.dry","op":"at_least","value":1},{"subject":"json","path":"$.up","op":"at_least","value":1},{"subject":"json","path":"$.cap","op":"at_least","value":1},{"subject":"json","path":"$.code","op":"at_least","value":1},{"subject":"json","path":"$.variable","op":"at_least","value":1}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -nc --argjson doctor $(grep -cF "envstack doctor --json" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson init $(grep -cF "envstack init --json" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson lint $(grep -cF "envstack lint --json" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson dry $(grep -cF "envstack up --dry-run --json" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson up $(grep -cF "envstack up --json" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson cap $(grep -cF "Stop after 8 tries" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson code $(grep -cF "**The repo'\''s code or its own compose file:**" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson variable $(grep -cF "**A variable only a person can set,**" agents/claude-code/skills/stack-onboard/SKILL.md) '\''{doctor: $doctor, init: $init, lint: $lint, dry: $dry, up: $up, cap: $cap, code: $code, variable: $variable}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.doctor' at_least '1'
	ps_expect json '.init' at_least '1'
	ps_expect json '.lint' at_least '1'
	ps_expect json '.dry' at_least '1'
	ps_expect json '.up' at_least '1'
	ps_expect json '.cap' at_least '1'
	ps_expect json '.code' at_least '1'
	ps_expect json '.variable' at_least '1'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

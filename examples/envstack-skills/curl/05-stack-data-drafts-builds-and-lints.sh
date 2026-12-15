#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 stack-data drafts, builds and lints
# plan: {"id":"SC-5","title":"stack-data drafts, builds and lints","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the stack-data skill
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the stack-data skill","cli":{"command":"bash","args":["-c","set -o pipefail; jq -nc --argjson infer $(grep -cF \"envstack data infer --json\" agents/claude-code/skills/stack-data/SKILL.md) --argjson datasets $(grep -cF \"3. Build the datasets the requirements need\" agents/claude-code/skills/stack-data/SKILL.md) --argjson load $(grep -cF \"envstack data load <dataset> --json\" agents/claude-code/skills/stack-data/SKILL.md) --argjson lint $(grep -cF \"envstack data lint --json\" agents/claude-code/skills/stack-data/SKILL.md) --argjson before $(grep -cF \"Lint the factories before you finish\" agents/claude-code/skills/stack-data/SKILL.md) --argjson reload $(grep -cF \"load every dataset you built once more\" agents/claude-code/skills/stack-data/SKILL.md) --argjson skipped $(grep -cF \"It lists what it couldn't check under\" agents/claude-code/skills/stack-data/SKILL.md) '{infer: $infer, datasets: $datasets, load: $load, lint: $lint, before: $before, reload: $reload, skipped: $skipped}'"]},"expect":[{"subject":"json","path":"$.infer","op":"at_least","value":1},{"subject":"json","path":"$.datasets","op":"at_least","value":1},{"subject":"json","path":"$.load","op":"at_least","value":1},{"subject":"json","path":"$.lint","op":"at_least","value":1},{"subject":"json","path":"$.before","op":"at_least","value":1},{"subject":"json","path":"$.reload","op":"at_least","value":1},{"subject":"json","path":"$.skipped","op":"at_least","value":1}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -nc --argjson infer $(grep -cF "envstack data infer --json" agents/claude-code/skills/stack-data/SKILL.md) --argjson datasets $(grep -cF "3. Build the datasets the requirements need" agents/claude-code/skills/stack-data/SKILL.md) --argjson load $(grep -cF "envstack data load <dataset> --json" agents/claude-code/skills/stack-data/SKILL.md) --argjson lint $(grep -cF "envstack data lint --json" agents/claude-code/skills/stack-data/SKILL.md) --argjson before $(grep -cF "Lint the factories before you finish" agents/claude-code/skills/stack-data/SKILL.md) --argjson reload $(grep -cF "load every dataset you built once more" agents/claude-code/skills/stack-data/SKILL.md) --argjson skipped $(grep -cF "It lists what it couldn'\''t check under" agents/claude-code/skills/stack-data/SKILL.md) '\''{infer: $infer, datasets: $datasets, load: $load, lint: $lint, before: $before, reload: $reload, skipped: $skipped}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.infer' at_least '1'
	ps_expect json '.datasets' at_least '1'
	ps_expect json '.load' at_least '1'
	ps_expect json '.lint' at_least '1'
	ps_expect json '.before' at_least '1'
	ps_expect json '.reload' at_least '1'
	ps_expect json '.skipped' at_least '1'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

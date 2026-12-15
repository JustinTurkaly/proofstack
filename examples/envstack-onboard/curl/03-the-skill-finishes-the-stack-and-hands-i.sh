#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The skill finishes the stack and hands it over safely
# plan: {"id":"SC-3","title":"The skill finishes the stack and hands it over safely","covers":["REQ-4","REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Read the finish, CLAUDE.md and pull request steps
# plan: {"id":"SC-3.1","kind":"cli","name":"Read the finish, CLAUDE.md and pull request steps","cli":{"command":"bash","args":["-c","set -o pipefail; jq -nc --argjson surface $(grep -cF \"A surface for each public surface\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson profile $(grep -cF \"One profile per service under test\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson factories $(grep -cF \"Starter factories drafted from the live schemas\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson branch $(grep -cF \"never commit to the default branch\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson secrets $(grep -cF \"never write a secret value into a file\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson claude $(grep -cF \"**Envstack and Proofstack** section\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson once $(grep -cF \"Follow that section once, end to end, on one plan\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson survives $(grep -cF \"evidence page still exists after the stack is down\" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson draft $(grep -cF \"open the pull request as a draft\" agents/claude-code/skills/stack-onboard/SKILL.md) '{surface: $surface, profile: $profile, factories: $factories, branch: $branch, secrets: $secrets, claude: $claude, once: $once, survives: $survives, draft: $draft}'"]},"expect":[{"subject":"json","path":"$.surface","op":"at_least","value":1},{"subject":"json","path":"$.profile","op":"at_least","value":1},{"subject":"json","path":"$.factories","op":"at_least","value":1},{"subject":"json","path":"$.branch","op":"at_least","value":1},{"subject":"json","path":"$.secrets","op":"at_least","value":1},{"subject":"json","path":"$.claude","op":"at_least","value":1},{"subject":"json","path":"$.once","op":"at_least","value":1},{"subject":"json","path":"$.survives","op":"at_least","value":1},{"subject":"json","path":"$.draft","op":"at_least","value":1}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -nc --argjson surface $(grep -cF "A surface for each public surface" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson profile $(grep -cF "One profile per service under test" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson factories $(grep -cF "Starter factories drafted from the live schemas" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson branch $(grep -cF "never commit to the default branch" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson secrets $(grep -cF "never write a secret value into a file" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson claude $(grep -cF "**Envstack and Proofstack** section" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson once $(grep -cF "Follow that section once, end to end, on one plan" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson survives $(grep -cF "evidence page still exists after the stack is down" agents/claude-code/skills/stack-onboard/SKILL.md) --argjson draft $(grep -cF "open the pull request as a draft" agents/claude-code/skills/stack-onboard/SKILL.md) '\''{surface: $surface, profile: $profile, factories: $factories, branch: $branch, secrets: $secrets, claude: $claude, once: $once, survives: $survives, draft: $draft}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.surface' at_least '1'
	ps_expect json '.profile' at_least '1'
	ps_expect json '.factories' at_least '1'
	ps_expect json '.branch' at_least '1'
	ps_expect json '.secrets' at_least '1'
	ps_expect json '.claude' at_least '1'
	ps_expect json '.once' at_least '1'
	ps_expect json '.survives' at_least '1'
	ps_expect json '.draft' at_least '1'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The skills draft a map and keep failing journeys honest
# plan: {"id":"SC-4","title":"The skills draft a map and keep failing journeys honest","covers":["REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Read the features and verify skills
# plan: {"id":"SC-4.1","kind":"cli","name":"Read the features and verify skills","cli":{"command":"sh","args":["-c","f=agents/claude-code/skills/features/SKILL.md v=agents/claude-code/skills/verify/SKILL.md; jq -nc --argjson draft $(grep -c 'top 3 to 5 features' $f) --argjson from $(grep -c 'routes and handlers, CLI commands' $f) --argjson seed $(grep -c \"write why in that feature's Gotchas\" $f) --argjson verify $(grep -c \"reason in that feature's Gotchas\" $v) '{draft: $draft, from: $from, seed: $seed, verify: $verify}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.draft","op":"at_least","value":1},{"subject":"json","path":"$.from","op":"equals","value":1},{"subject":"json","path":"$.seed","op":"equals","value":1},{"subject":"json","path":"$.verify","op":"equals","value":1}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'f=agents/claude-code/skills/features/SKILL.md v=agents/claude-code/skills/verify/SKILL.md; jq -nc --argjson draft $(grep -c '\''top 3 to 5 features'\'' $f) --argjson from $(grep -c '\''routes and handlers, CLI commands'\'' $f) --argjson seed $(grep -c "write why in that feature'\''s Gotchas" $f) --argjson verify $(grep -c "reason in that feature'\''s Gotchas" $v) '\''{draft: $draft, from: $from, seed: $seed, verify: $verify}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.draft' at_least '1'
	ps_expect json '.from' equals '1'
	ps_expect json '.seed' equals '1'
	ps_expect json '.verify' equals '1'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

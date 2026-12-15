#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 stack-up proves the stack healthy before tests
# plan: {"id":"SC-3","title":"stack-up proves the stack healthy before tests","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Read the stack-up skill
# plan: {"id":"SC-3.1","kind":"cli","name":"Read the stack-up skill","cli":{"command":"bash","args":["-c","set -o pipefail; jq -nc --argjson doctor $(grep -cF \"envstack doctor --json\" agents/claude-code/skills/stack-up/SKILL.md) --argjson dry $(grep -cF \"envstack up --dry-run --json\" agents/claude-code/skills/stack-up/SKILL.md) --argjson up $(grep -cF \"envstack up --json\" agents/claude-code/skills/stack-up/SKILL.md) --argjson health $(grep -cF \"envstack health --json\" agents/claude-code/skills/stack-up/SKILL.md) --argjson refuse $(grep -cF \"Don't run tests against a stack that isn't healthy\" agents/claude-code/skills/stack-up/SKILL.md) --argjson every $(grep -cF \"must be true, and so must every entry\" agents/claude-code/skills/stack-up/SKILL.md) '{doctor: $doctor, dry: $dry, up: $up, health: $health, refuse: $refuse, every: $every}'"]},"expect":[{"subject":"json","path":"$.doctor","op":"equals","value":1},{"subject":"json","path":"$.dry","op":"equals","value":1},{"subject":"json","path":"$.up","op":"equals","value":1},{"subject":"json","path":"$.health","op":"equals","value":1},{"subject":"json","path":"$.refuse","op":"equals","value":1},{"subject":"json","path":"$.every","op":"equals","value":1}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; jq -nc --argjson doctor $(grep -cF "envstack doctor --json" agents/claude-code/skills/stack-up/SKILL.md) --argjson dry $(grep -cF "envstack up --dry-run --json" agents/claude-code/skills/stack-up/SKILL.md) --argjson up $(grep -cF "envstack up --json" agents/claude-code/skills/stack-up/SKILL.md) --argjson health $(grep -cF "envstack health --json" agents/claude-code/skills/stack-up/SKILL.md) --argjson refuse $(grep -cF "Don'\''t run tests against a stack that isn'\''t healthy" agents/claude-code/skills/stack-up/SKILL.md) --argjson every $(grep -cF "must be true, and so must every entry" agents/claude-code/skills/stack-up/SKILL.md) '\''{doctor: $doctor, dry: $dry, up: $up, health: $health, refuse: $refuse, every: $every}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect json '.doctor' equals '1'
	ps_expect json '.dry' equals '1'
	ps_expect json '.up' equals '1'
	ps_expect json '.health' equals '1'
	ps_expect json '.refuse' equals '1'
	ps_expect json '.every' equals '1'
}

# step: SC-3.2 Run doctor on a small stack file
# plan: {"id":"SC-3.2","kind":"cli","name":"Run doctor on a small stack file","cli":{"command":"envstack","args":["doctor","--json","--file","examples/envstack-ensure/stack/envstack.yaml"]},"expect":[{"subject":"json","path":"$.stack","op":"equals","value":"notes"},{"subject":"json","path":"$.checks[0].id","op":"equals","value":"stack-file"},{"subject":"json","path":"$.checks[0].status","op":"equals","value":"pass"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'doctor' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-ensure/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect json '.stack' equals '"notes"'
	ps_expect json '.checks[0].id' equals '"stack-file"'
	ps_expect json '.checks[0].status' equals '"pass"'
}

# step: SC-3.3 Dry-run up on the same stack file
# plan: {"id":"SC-3.3","kind":"cli","name":"Dry-run up on the same stack file","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","examples/envstack-ensure/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stack","op":"equals","value":"notes"},{"subject":"json","path":"$.dry_run","op":"equals","value":true}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-ensure/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stack' equals '"notes"'
	ps_expect json '.dry_run' equals 'true'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 A finding without its proof is refused
# plan: {"id":"SC-6","title":"A finding without its proof is refused","covers":["REQ-2","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Rerun a findings file with mistakes
# plan: {"id":"SC-6.1","kind":"cli","name":"Rerun a findings file with mistakes","cli":{"command":"sh","args":["-c","proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings-bad.json; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.problems[0].path","op":"equals","value":"$.findings[0].want"},{"subject":"json","path":"$.problems[1].path","op":"equals","value":"$.findings[1].ears"},{"subject":"json","path":"$.problems[2].path","op":"equals","value":"$.findings[1].plan_step"},{"subject":"stderr","op":"equals","value":"2\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings-bad.json; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.problems[0].path' equals '"$.findings[0].want"'
	ps_expect json '.problems[1].path' equals '"$.findings[1].ears"'
	ps_expect json '.problems[2].path' equals '"$.findings[1].plan_step"'
	ps_expect stderr '' equals '"2\n"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A gap in the spec comes with an EARS line and a plan step
# plan: {"id":"SC-3","title":"A gap in the spec comes with an EARS line and a plan step","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Rerun the findings and read the gap's proposal
# plan: {"id":"SC-3.1","kind":"cli","name":"Rerun the findings and read the gap's proposal","cli":{"command":"sh","args":["-c","proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kept[1].kind","op":"equals","value":"missing-requirement"},{"subject":"json","path":"$.kept[1].ears","op":"equals","value":"If the discount is more than the price, then the price tool shall print total: 0."},{"subject":"json","path":"$.kept[1].plan_step.id","op":"equals","value":"SC-2.1"},{"subject":"json","path":"$.kept[1].plan_step.kind","op":"equals","value":"cli"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kept[1].kind' equals '"missing-requirement"'
	ps_expect json '.kept[1].ears' equals '"If the discount is more than the price, then the price tool shall print total: 0."'
	ps_expect json '.kept[1].plan_step.id' equals '"SC-2.1"'
	ps_expect json '.kept[1].plan_step.kind' equals '"cli"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Remarks and findings that don't reproduce are left out
# plan: {"id":"SC-2","title":"Remarks and findings that don't reproduce are left out","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Rerun the five findings and read what was left out
# plan: {"id":"SC-2.1","kind":"cli","name":"Rerun the five findings and read what was left out","cli":{"command":"sh","args":["-c","proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.dropped[0].id","op":"equals","value":"F3"},{"subject":"json","path":"$.dropped[0].reason","op":"equals","value":"no command shows it, so it is a remark, not a finding"},{"subject":"json","path":"$.dropped[1].id","op":"equals","value":"F4"},{"subject":"json","path":"$.dropped[1].reason","op":"equals","value":"the rerun gave the output the intent requires, so it didn't reproduce"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.dropped[0].id' equals '"F3"'
	ps_expect json '.dropped[0].reason' equals '"no command shows it, so it is a remark, not a finding"'
	ps_expect json '.dropped[1].id' equals '"F4"'
	ps_expect json '.dropped[1].reason' equals '"the rerun gave the output the intent requires, so it didn'\''t reproduce"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

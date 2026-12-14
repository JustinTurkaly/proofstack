#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 No kept finding is a passing review
# plan: {"id":"SC-5","title":"No kept finding is a passing review","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Rerun a clean review
# plan: {"id":"SC-5.1","kind":"cli","name":"Rerun a clean review","cli":{"command":"sh","args":["-c","proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings-clean.json; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.kept","op":"equals","value":[]},{"subject":"json","path":"$.summary.dropped","op":"equals","value":2},{"subject":"json","path":"$.blocking","op":"equals","value":false},{"subject":"stderr","op":"equals","value":"0\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings-clean.json; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.kept' equals '[]'
	ps_expect json '.summary.dropped' equals '2'
	ps_expect json '.blocking' equals 'false'
	ps_expect stderr '' equals '"0\n"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

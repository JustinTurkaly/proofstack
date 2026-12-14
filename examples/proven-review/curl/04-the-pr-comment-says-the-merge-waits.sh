#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The PR comment says the merge waits
# plan: {"id":"SC-4","title":"The PR comment says the merge waits","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Write the PR comment for the five findings
# plan: {"id":"SC-4.1","kind":"cli","name":"Write the PR comment for the five findings","cli":{"command":"sh","args":["-c","t=$(mktemp); proofstack findings --dir examples/proven-review/fixtures --markdown \"$t\" examples/proven-review/fixtures/findings.json >/dev/null; echo $? >&2; cat \"$t\"; rm -f \"$t\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"<!-- proofstack-review -->"},{"subject":"stdout","op":"contains","value":"2 findings reproduce, so this PR doesn't merge until they're fixed."},{"subject":"stdout","op":"contains","value":"Proposed requirement:"},{"subject":"stderr","op":"equals","value":"1\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 't=$(mktemp); proofstack findings --dir examples/proven-review/fixtures --markdown "$t" examples/proven-review/fixtures/findings.json >/dev/null; echo $? >&2; cat "$t"; rm -f "$t"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"<!-- proofstack-review -->"'
	ps_expect stdout '' contains '"2 findings reproduce, so this PR doesn'\''t merge until they'\''re fixed."'
	ps_expect stdout '' contains '"Proposed requirement:"'
	ps_expect stderr '' equals '"1\n"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

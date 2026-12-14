#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Findings that still break are kept and shared root causes merge
# plan: {"id":"SC-1","title":"Findings that still break are kept and shared root causes merge","covers":["REQ-3","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Rerun the five findings, which exits 1 for the kept ones
# plan: {"id":"SC-1.1","kind":"cli","name":"Rerun the five findings, which exits 1 for the kept ones","cli":{"command":"sh","args":["-c","proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.summary","op":"equals","value":{"findings":5,"kept":2,"merged":1,"dropped":2}},{"subject":"json","path":"$.kept[0].ids","op":"equals","value":["F1","F2"]},{"subject":"json","path":"$.kept[0].reviewers","op":"equals","value":["reviewer-1","reviewer-2"]},{"subject":"json","path":"$.kept[0].repros[0].output","op":"equals","value":"total: 110\n"},{"subject":"json","path":"$.kept[0].repros[0].broken","op":"equals","value":["output lacks \"total: 90\""]},{"subject":"json","path":"$.kept[1].id","op":"equals","value":"F5"},{"subject":"json","path":"$.blocking","op":"equals","value":true},{"subject":"stderr","op":"equals","value":"1\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json findings --dir examples/proven-review/fixtures examples/proven-review/fixtures/findings.json; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.summary' equals '{"findings":5,"kept":2,"merged":1,"dropped":2}'
	ps_expect json '.kept[0].ids' equals '["F1","F2"]'
	ps_expect json '.kept[0].reviewers' equals '["reviewer-1","reviewer-2"]'
	ps_expect json '.kept[0].repros[0].output' equals '"total: 110\n"'
	ps_expect json '.kept[0].repros[0].broken' equals '["output lacks \"total: 90\""]'
	ps_expect json '.kept[1].id' equals '"F5"'
	ps_expect json '.blocking' equals 'true'
	ps_expect stderr '' equals '"1\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

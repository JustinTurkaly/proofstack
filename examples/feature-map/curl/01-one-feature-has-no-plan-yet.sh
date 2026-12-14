#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 One feature has no plan yet
# plan: {"id":"SC-1","title":"One feature has no plan yet","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Check the app map's coverage, which exits 1 for the gap
# plan: {"id":"SC-1.1","kind":"cli","name":"Check the app map's coverage, which exits 1 for the gap","cli":{"command":"sh","args":["-c","proofstack --json coverage --features examples/feature-map/fixtures/app/features; echo $? >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.features.summary.features","op":"equals","value":3},{"subject":"json","path":"$.features.summary.covered","op":"equals","value":2},{"subject":"json","path":"$.features.gaps","op":"equals","value":["Ad groups (ad-groups.md) names no plan"]},{"subject":"json","path":"$.features.features[1].title","op":"equals","value":"Sign-in"},{"subject":"json","path":"$.features.features[1].requirements[0].covered_by","op":"equals","value":["plans/sign-in.json#SC-1"]},{"subject":"json","path":"$.features.features[1].requirements[1].covered_by","op":"equals","value":["plans/sign-in.json#SC-2"]},{"subject":"json","path":"$.features.features[2].requirements[0].id","op":"equals","value":"REQ-3"},{"subject":"stderr","op":"equals","value":"1\n"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json coverage --features examples/feature-map/fixtures/app/features; echo $? >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.features.summary.features' equals '3'
	ps_expect json '.features.summary.covered' equals '2'
	ps_expect json '.features.gaps' equals '["Ad groups (ad-groups.md) names no plan"]'
	ps_expect json '.features.features[1].title' equals '"Sign-in"'
	ps_expect json '.features.features[1].requirements[0].covered_by' equals '["plans/sign-in.json#SC-1"]'
	ps_expect json '.features.features[1].requirements[1].covered_by' equals '["plans/sign-in.json#SC-2"]'
	ps_expect json '.features.features[2].requirements[0].id' equals '"REQ-3"'
	ps_expect stderr '' equals '"1\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

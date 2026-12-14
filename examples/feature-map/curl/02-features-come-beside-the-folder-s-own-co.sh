#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Features come beside the folder's own coverage
# plan: {"id":"SC-2","title":"Features come beside the folder's own coverage","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Check a test folder's coverage with the map
# plan: {"id":"SC-2.1","kind":"cli","name":"Check a test folder's coverage with the map","cli":{"command":"sh","args":["-c","proofstack --json coverage --features examples/feature-map/fixtures/app/features examples/curl-cookies/curl | jq -c '{complete: .coverage.complete, covered: .coverage.summary.covered, features: .features.complete, gaps: .features.gaps}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.complete","op":"equals","value":true},{"subject":"json","path":"$.covered","op":"equals","value":3},{"subject":"json","path":"$.features","op":"equals","value":false},{"subject":"json","path":"$.gaps","op":"equals","value":["Ad groups (ad-groups.md) names no plan"]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json coverage --features examples/feature-map/fixtures/app/features examples/curl-cookies/curl | jq -c '\''{complete: .coverage.complete, covered: .coverage.summary.covered, features: .features.complete, gaps: .features.gaps}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.complete' equals 'true'
	ps_expect json '.covered' equals '3'
	ps_expect json '.features' equals 'false'
	ps_expect json '.gaps' equals '["Ad groups (ad-groups.md) names no plan"]'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

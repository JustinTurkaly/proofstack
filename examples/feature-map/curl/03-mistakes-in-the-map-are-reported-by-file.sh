#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Mistakes in the map are reported by file and line
# plan: {"id":"SC-3","title":"Mistakes in the map are reported by file and line","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Check the broken map's coverage
# plan: {"id":"SC-3.1","kind":"cli","name":"Check the broken map's coverage","cli":{"command":"sh","args":["-c","proofstack --json coverage --features examples/feature-map/fixtures/broken/features > /tmp/proofstack-features-broken.json; code=$?; jq -c --argjson code $code '{code: $code, gaps: (.features.gaps | join(\"\\n\"))}' /tmp/proofstack-features-broken.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.gaps","op":"contains","value":"README.md:4: links billing.md, which isn't in the folder"},{"subject":"json","path":"$.gaps","op":"contains","value":"exports.md: isn't listed in README.md"},{"subject":"json","path":"$.gaps","op":"contains","value":"reports.md: has no \"## How to get to it\" section"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack --json coverage --features examples/feature-map/fixtures/broken/features > /tmp/proofstack-features-broken.json; code=$?; jq -c --argjson code $code '\''{code: $code, gaps: (.features.gaps | join("\n"))}'\'' /tmp/proofstack-features-broken.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.gaps' contains '"README.md:4: links billing.md, which isn'\''t in the folder"'
	ps_expect json '.gaps' contains '"exports.md: isn'\''t listed in README.md"'
	ps_expect json '.gaps' contains '"reports.md: has no \"## How to get to it\" section"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

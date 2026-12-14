#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A Hurl plan runs green through exec
# plan: {"id":"SC-3","title":"A Hurl plan runs green through exec","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run the greeting plan with Hurl through exec
# plan: {"id":"SC-3.1","kind":"cli","name":"Run the greeting plan with Hurl through exec","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && envstack exec --file examples/envstack-up/stack/envstack.yaml --instance exec -- proofstack run -o \"$d/run.json\" examples/envstack-exec/hurl >/dev/null 2>\"$d/err\"; code=$?; jq -c --argjson code \"$code\" '{code: $code, passed: .summary.passed, failed: .summary.failed, runner: .runner}' \"$d/run.json\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":0},{"subject":"json","path":"$.passed","op":"equals","value":1},{"subject":"json","path":"$.failed","op":"equals","value":0}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && envstack exec --file examples/envstack-up/stack/envstack.yaml --instance exec -- proofstack run -o "$d/run.json" examples/envstack-exec/hurl >/dev/null 2>"$d/err"; code=$?; jq -c --argjson code "$code" '\''{code: $code, passed: .summary.passed, failed: .summary.failed, runner: .runner}'\'' "$d/run.json"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '0'
	ps_expect json '.passed' equals '1'
	ps_expect json '.failed' equals '0'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A seed that fails shows Envstack's own error
# plan: {"id":"SC-3","title":"A seed that fails shows Envstack's own error","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Run a plan that seeds from a missing factory
# plan: {"id":"SC-3.1","kind":"cli","name":"Run a plan that seeds from a missing factory","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-seed-bad /tmp/envstack-seed-ran && cp -r examples/envstack-seed/fixtures/bad-factory /tmp/envstack-seed-bad && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml /tmp/envstack-seed-bad >/dev/null 2>&1; code=$?; test -e /tmp/envstack-seed-ran || echo no later step ran >&2; jq --argjson code \"$code\" '{code: $code, status, step: .scenarios[0].steps[0].status, error: .scenarios[0].steps[0].error}' /tmp/envstack-seed-bad/.proofstack/run.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.code","op":"equals","value":1},{"subject":"json","path":"$.status","op":"equals","value":"failed"},{"subject":"json","path":"$.step","op":"equals","value":"failed"},{"subject":"json","path":"$.error","op":"contains","value":"envstack data make widget --set title=never made"},{"subject":"json","path":"$.error","op":"contains","value":"fix: "},{"subject":"stderr","op":"contains","value":"no later step ran"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-seed-bad /tmp/envstack-seed-ran && cp -r examples/envstack-seed/fixtures/bad-factory /tmp/envstack-seed-bad && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml /tmp/envstack-seed-bad >/dev/null 2>&1; code=$?; test -e /tmp/envstack-seed-ran || echo no later step ran >&2; jq --argjson code "$code" '\''{code: $code, status, step: .scenarios[0].steps[0].status, error: .scenarios[0].steps[0].error}'\'' /tmp/envstack-seed-bad/.proofstack/run.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.code' equals '1'
	ps_expect json '.status' equals '"failed"'
	ps_expect json '.step' equals '"failed"'
	ps_expect json '.error' contains '"envstack data make widget --set title=never made"'
	ps_expect json '.error' contains '"fix: "'
	ps_expect stderr '' contains '"no later step ran"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

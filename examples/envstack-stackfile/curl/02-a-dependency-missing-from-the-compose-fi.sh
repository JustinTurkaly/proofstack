#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A dependency missing from the compose file stops the plan
# plan: {"id":"SC-2","title":"A dependency missing from the compose file stops the plan","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Plan a stack whose redis isn't in compose.yaml
# plan: {"id":"SC-2.1","kind":"cli","name":"Plan a stack whose redis isn't in compose.yaml","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","examples/envstack-stackfile/fixtures/missing-dep/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.problems[0].line","op":"equals","value":7},{"subject":"json","path":"$.error.problems[0].path","op":"equals","value":"$.dependencies.redis"},{"subject":"json","path":"$.error.problems[0].message","op":"contains","value":"is not a service in compose.yaml"},{"subject":"json","path":"$.error.problems[0].fix","op":"exists"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stackfile/fixtures/missing-dep/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.problems[0].line' equals '7'
	ps_expect json '.error.problems[0].path' equals '"$.dependencies.redis"'
	ps_expect json '.error.problems[0].message' contains '"is not a service in compose.yaml"'
	ps_expect json '.error.problems[0].fix' exists
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

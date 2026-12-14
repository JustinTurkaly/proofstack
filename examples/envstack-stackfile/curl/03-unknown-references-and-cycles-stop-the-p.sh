#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Unknown references and cycles stop the plan
# plan: {"id":"SC-3","title":"Unknown references and cycles stop the plan","covers":["REQ-1","REQ-3","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Plan a stack that uses ${queue.url}
# plan: {"id":"SC-3.1","kind":"cli","name":"Plan a stack that uses ${queue.url}","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","examples/envstack-stackfile/fixtures/bad-ref/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems[0].line","op":"equals","value":7},{"subject":"json","path":"$.error.problems[0].message","op":"contains","value":"${queue.url}"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stackfile/fixtures/bad-ref/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems[0].line' equals '7'
	ps_expect json '.error.problems[0].message' contains '"${queue.url}"'
}

# step: SC-3.2 Plan a stack where api and worker need each other
# plan: {"id":"SC-3.2","kind":"cli","name":"Plan a stack where api and worker need each other","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","examples/envstack-stackfile/fixtures/cycle/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"api → worker → api"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stackfile/fixtures/cycle/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"api → worker → api"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

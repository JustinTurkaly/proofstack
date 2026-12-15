#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 lint names what will likely break
# plan: {"id":"SC-4","title":"lint names what will likely break","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Lint the stack file with four problems
# plan: {"id":"SC-4.1","kind":"cli","name":"Lint the stack file with four problems","cli":{"command":"envstack","args":["lint","--json","--file","examples/envstack-init/lint/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.errors","op":"equals","value":0},{"subject":"json","path":"$.warnings","op":"equals","value":4},{"subject":"json","path":"$.problems[0].rule","op":"equals","value":"no-healthcheck"},{"subject":"json","path":"$.problems[1].rule","op":"equals","value":"no-ready-check"},{"subject":"json","path":"$.problems[2].rule","op":"equals","value":"not-covered"},{"subject":"json","path":"$.problems[3].rule","op":"equals","value":"secret-value"},{"subject":"json","path":"$.problems[3].line","op":"equals","value":16},{"subject":"json","path":"$.problems[3].fix","op":"contains","value":"${env.API_TOKEN}"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'lint' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-init/lint/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.errors' equals '0'
	ps_expect json '.warnings' equals '4'
	ps_expect json '.problems[0].rule' equals '"no-healthcheck"'
	ps_expect json '.problems[1].rule' equals '"no-ready-check"'
	ps_expect json '.problems[2].rule' equals '"not-covered"'
	ps_expect json '.problems[3].rule' equals '"secret-value"'
	ps_expect json '.problems[3].line' equals '16'
	ps_expect json '.problems[3].fix' contains '"${env.API_TOKEN}"'
}

# step: SC-4.2 Lint it again with --strict
# plan: {"id":"SC-4.2","kind":"cli","name":"Lint it again with --strict","cli":{"command":"envstack","args":["lint","--strict","--file","examples/envstack-init/lint/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"WARN"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'lint' \
		--arg '--strict' \
		--arg '--file' \
		--arg 'examples/envstack-init/lint/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"WARN"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

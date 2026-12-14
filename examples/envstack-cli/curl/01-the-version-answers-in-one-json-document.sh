#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The version answers in one JSON document
# plan: {"id":"SC-1","title":"The version answers in one JSON document","covers":["REQ-1","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Print the version as JSON
# plan: {"id":"SC-1.1","kind":"cli","name":"Print the version as JSON","cli":{"command":"envstack","args":["version","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.schemas.stack","op":"equals","value":"envstack.stack/v1"},{"subject":"json","path":"$.schemas.report","op":"equals","value":"envstack.report/v1"},{"subject":"json","path":"$.version","op":"exists"},{"subject":"stderr","op":"is_empty"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'version' \
		--arg '--json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.schemas.stack' equals '"envstack.stack/v1"'
	ps_expect json '.schemas.report' equals '"envstack.report/v1"'
	ps_expect json '.version' exists
	ps_expect stderr '' is_empty
}

# step: SC-1.2 Count the JSON documents on stdout, keeping envstack's exit code
# plan: {"id":"SC-1.2","kind":"cli","name":"Count the JSON documents on stdout, keeping envstack's exit code","cli":{"command":"bash","args":["-c","set -o pipefail; envstack version --json | jq -s length"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"1\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack version --json | jq -s length'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"1\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

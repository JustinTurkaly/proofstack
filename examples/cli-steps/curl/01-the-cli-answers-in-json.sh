#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The CLI answers in JSON
# plan: {"id":"SC-1","title":"The CLI answers in JSON","covers":["REQ-2","REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Print the version as JSON
# plan: {"id":"SC-1.1","kind":"cli","name":"Print the version as JSON","cli":{"command":"proofstack","args":["version","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.schemas.run","op":"equals","value":"proofstack.run/v1"},{"subject":"stderr","op":"is_empty"},{"subject":"duration","op":"less_than","value":10000}],"capture":[{"name":"run_schema","subject":"json","path":"$.schemas.run"},{"name":"version_code","subject":"exit_code"},{"name":"version_err","subject":"stderr"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'version' \
		--arg '--json'
	ps_capture 'run_schema' json '.schemas.run'
	ps_capture 'version_code' exit_code ''
	ps_capture 'version_err' stderr ''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.schemas.run' equals '"proofstack.run/v1"'
	ps_expect stderr '' is_empty
	ps_expect duration '' less_than '10000'
}

# step: SC-1.2 Run an unknown command
# plan: {"id":"SC-1.2","kind":"cli","name":"Run an unknown command","cli":{"command":"sh","args":["-c","proofstack \"$WORD\" --json"],"env":[{"name":"WORD","value":"not-{{version_code}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"not-0"},{"subject":"json","path":"$.error.fix","op":"contains","value":"proofstack help"}],"capture":[{"name":"unknown_out","subject":"stdout"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack "$WORD" --json' \
		--env 'WORD=not-{{version_code}}'
	ps_capture 'unknown_out' stdout ''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"not-0"'
	ps_expect json '.error.fix' contains '"proofstack help"'
}

# step: SC-1.3 Ask where the loop stands in the example's folder
# plan: {"id":"SC-1.3","kind":"cli","name":"Ask where the loop stands in the example's folder","cli":{"command":"proofstack","args":["--json","status","."],"dir":"examples/campaign-sync"},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.stage","op":"exists"},{"subject":"json","path":"$.next","op":"exists"}]}
step_3() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'status' \
		--arg '.' \
		--dir 'examples/campaign-sync'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.stage' exists
	ps_expect json '.next' exists
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

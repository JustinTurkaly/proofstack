#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Failures come back as error JSON with a fix
# plan: {"id":"SC-2","title":"Failures come back as error JSON with a fix","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run a command with an argument it doesn't take
# plan: {"id":"SC-2.1","kind":"cli","name":"Run a command with an argument it doesn't take","cli":{"command":"envstack","args":["init","extra","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"init doesn't take"},{"subject":"json","path":"$.error.fix","op":"contains","value":"flags only"},{"subject":"stderr","op":"is_empty"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'init' \
		--arg 'extra' \
		--arg '--json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"init doesn'\''t take"'
	ps_expect json '.error.fix' contains '"flags only"'
	ps_expect stderr '' is_empty
}

# step: SC-2.2 Run an unknown command
# plan: {"id":"SC-2.2","kind":"cli","name":"Run an unknown command","cli":{"command":"envstack","args":["--json","nope"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"nope"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack help"},{"subject":"stderr","op":"is_empty"}]}
step_2() {
	ps_cli 'envstack' \
		--arg '--json' \
		--arg 'nope'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"nope"'
	ps_expect json '.error.fix' contains '"envstack help"'
	ps_expect stderr '' is_empty
}

# step: SC-2.3 Count the documents an error prints
# plan: {"id":"SC-2.3","kind":"cli","name":"Count the documents an error prints","cli":{"command":"sh","args":["-c","envstack nope --json | jq -s length"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"1\n"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack nope --json | jq -s length'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"1\n"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

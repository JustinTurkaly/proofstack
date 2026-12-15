#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Bad input is refused
# plan: {"id":"SC-4","title":"Bad input is refused","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 No source file
# plan: {"id":"SC-4.1","kind":"cli","name":"No source file","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack --json mutate tests/curl"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"no source file given"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack --json mutate tests/curl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"no source file given"'
}

# step: SC-4.2 A requirement no test covers
# plan: {"id":"SC-4.2","kind":"cli","name":"A requirement no test covers","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack --json mutate --src REQ-9=fees.py tests/curl"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"no test covers REQ-9"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack --json mutate --src REQ-9=fees.py tests/curl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"no test covers REQ-9"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

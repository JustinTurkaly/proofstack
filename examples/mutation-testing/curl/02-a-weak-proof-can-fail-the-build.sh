#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A weak proof can fail the build
# plan: {"id":"SC-2","title":"A weak proof can fail the build","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run with --fail-weak
# plan: {"id":"SC-2.1","kind":"cli","name":"Run with --fail-weak","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack --json mutate --src REQ-1=fees.py --src REQ-2=loans.py --fail-weak tests/curl"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.mutation.status","op":"equals","value":"weak"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack --json mutate --src REQ-1=fees.py --src REQ-2=loans.py --fail-weak tests/curl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.mutation.status' equals '"weak"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

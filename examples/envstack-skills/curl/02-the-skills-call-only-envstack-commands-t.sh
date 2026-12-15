#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The skills call only envstack commands the CLI has
# plan: {"id":"SC-2","title":"The skills call only envstack commands the CLI has","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the stack skills test
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the stack skills test","cli":{"command":"bash","args":["-c","set -o pipefail; go test -count=1 -run '^TestPluginStackSkills$' -v ./cmd/envstack 2>&1 | grep -E '^(--- |ok|FAIL)'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--- PASS: TestPluginStackSkills"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; go test -count=1 -run '\''^TestPluginStackSkills$'\'' -v ./cmd/envstack 2>&1 | grep -E '\''^(--- |ok|FAIL)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--- PASS: TestPluginStackSkills"'
}

# step: SC-2.2 Run the Proofstack skills test
# plan: {"id":"SC-2.2","kind":"cli","name":"Run the Proofstack skills test","cli":{"command":"bash","args":["-c","set -o pipefail; go test -count=1 -run '^TestPluginSkills$' -v ./cmd/proofstack 2>&1 | grep -E '^(--- |ok|FAIL)'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--- PASS: TestPluginSkills"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; go test -count=1 -run '\''^TestPluginSkills$'\'' -v ./cmd/proofstack 2>&1 | grep -E '\''^(--- |ok|FAIL)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--- PASS: TestPluginSkills"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

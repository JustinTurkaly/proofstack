#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The folder a Mac needs, and a plan with mistakes
# plan: {"id":"SC-4","title":"The folder a Mac needs, and a plan with mistakes","covers":["REQ-1","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Emit the app's plan
# plan: {"id":"SC-4.1","kind":"cli","name":"Emit the app's plan","cli":{"command":"sh","args":["-c","rm -rf /tmp/app-emit && proofstack emit --to xcuitest -o /tmp/app-emit examples/app-steps/app/plan.json >&2 && bash -n /tmp/app-emit/export-results.sh && ls /tmp/app-emit && diff -r --exclude=TallyTests.swift --exclude=results examples/app-steps/app/TallyUITests /tmp/app-emit"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"ProofstackSteps.swift"},{"subject":"stdout","op":"contains","value":"export-results.sh"},{"subject":"stdout","op":"contains","value":"xcuitest.json"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/app-emit && proofstack emit --to xcuitest -o /tmp/app-emit examples/app-steps/app/plan.json >&2 && bash -n /tmp/app-emit/export-results.sh && ls /tmp/app-emit && diff -r --exclude=TallyTests.swift --exclude=results examples/app-steps/app/TallyUITests /tmp/app-emit'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"ProofstackSteps.swift"'
	ps_expect stdout '' contains '"export-results.sh"'
	ps_expect stdout '' contains '"xcuitest.json"'
}

# step: SC-4.2 Validate a plan with three mistakes
# plan: {"id":"SC-4.2","kind":"cli","name":"Validate a plan with three mistakes","cli":{"command":"sh","args":["-c","proofstack validate examples/app-steps/fixtures/bad.json 2>&1"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"an app step has no status to check"},{"subject":"stdout","op":"contains","value":"a scenario of its own"},{"subject":"stdout","op":"contains","value":"wait in the Swift test"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'proofstack validate examples/app-steps/fixtures/bad.json 2>&1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"an app step has no status to check"'
	ps_expect stdout '' contains '"a scenario of its own"'
	ps_expect stdout '' contains '"wait in the Swift test"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

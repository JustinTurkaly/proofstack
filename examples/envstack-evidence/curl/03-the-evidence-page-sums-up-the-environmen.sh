#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The evidence page sums up the environment, with the full report one click away
# plan: {"id":"SC-3","title":"The evidence page sums up the environment, with the full report one click away","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Read the evidence page for dataset five
# plan: {"id":"SC-3.1","kind":"cli","name":"Read the evidence page for dataset five","covers":["REQ-3"],"cli":{"command":"sh","args":["-c","f=out/evidence-envstack-evidence-five.html; grep -o 'Ran against notes · evidence' $f; grep -o 'loaded five, seed [0-9]*' $f; grep -o '<dt>db</dt><dd>[a-z]*' $f; grep -o '<summary>Full health report</summary>' $f"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"Ran against notes · evidence"},{"subject":"stdout","op":"contains","value":"loaded five, seed"},{"subject":"stdout","op":"contains","value":"<dt>db</dt><dd>"},{"subject":"stdout","op":"contains","value":"Full health report"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'f=out/evidence-envstack-evidence-five.html; grep -o '\''Ran against notes · evidence'\'' $f; grep -o '\''loaded five, seed [0-9]*'\'' $f; grep -o '\''<dt>db</dt><dd>[a-z]*'\'' $f; grep -o '\''<summary>Full health report</summary>'\'' $f'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"Ran against notes · evidence"'
	ps_expect stdout '' contains '"loaded five, seed"'
	ps_expect stdout '' contains '"<dt>db</dt><dd>"'
	ps_expect stdout '' contains '"Full health report"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

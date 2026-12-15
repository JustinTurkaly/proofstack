#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page has a lane per hop
# plan: {"id":"SC-4","title":"The evidence page has a lane per hop","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Look for the hops in the evidence page
# plan: {"id":"SC-4.1","kind":"cli","name":"Look for the hops in the evidence page","cli":{"command":"sh","args":["-c","f=/tmp/chain-run/evidence.html; grep -q '\"hops\":\\[{\"service\":\"orders\"' $f && grep -q '\"service\":\"kitchen\",\"label\":\"message on' $f && grep -q 'rplanes' $f && grep -q 'hops through the services' $f && echo has-lanes"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"has-lanes"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'f=/tmp/chain-run/evidence.html; grep -q '\''"hops":\[{"service":"orders"'\'' $f && grep -q '\''"service":"kitchen","label":"message on'\'' $f && grep -q '\''rplanes'\'' $f && grep -q '\''hops through the services'\'' $f && echo has-lanes'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"has-lanes"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

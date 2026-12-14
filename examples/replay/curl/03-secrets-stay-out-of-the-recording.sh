#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Secrets stay out of the recording
# plan: {"id":"SC-3","title":"Secrets stay out of the recording","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Search the outputs for the token
# plan: {"id":"SC-3.1","kind":"cli","name":"Search the outputs for the token","cli":{"command":"sh","args":["-c","if grep -rlF \"$TOKEN\" /tmp/replay-demo/.proofstack /tmp/replay-demo/evidence.html; then echo leaked; else echo clean; fi"],"env":[{"name":"TOKEN","value":"{{demo_token}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"clean"},{"subject":"stdout","op":"contains","value":"leaked","not":true}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'if grep -rlF "$TOKEN" /tmp/replay-demo/.proofstack /tmp/replay-demo/evidence.html; then echo leaked; else echo clean; fi' \
		--env 'TOKEN={{demo_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"clean"'
	ps_expect --not stdout '' contains '"leaked"'
}

# step: SC-3.2 See the token masked in the order step
# plan: {"id":"SC-3.2","kind":"cli","name":"See the token masked in the order step","cli":{"command":"proofstack","args":["replay","show","/tmp/replay-demo","SC-1.1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"token=••••"}]}
step_2() {
	ps_cli 'proofstack' \
		--arg 'replay' \
		--arg 'show' \
		--arg '/tmp/replay-demo' \
		--arg 'SC-1.1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"token=••••"'
}

# step: SC-3.3 See the token masked in a request path
# plan: {"id":"SC-3.3","kind":"cli","name":"See the token masked in a request path","cli":{"command":"proofstack","args":["--json","replay","show","/tmp/replay-demo","SC-1.5"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.request.path","op":"equals","value":"/orders/••••"}]}
step_3() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'replay' \
		--arg 'show' \
		--arg '/tmp/replay-demo' \
		--arg 'SC-1.5'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.request.path' equals '"/orders/••••"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

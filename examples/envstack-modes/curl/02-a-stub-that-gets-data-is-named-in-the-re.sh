#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A stub that gets data is named in the report
# plan: {"id":"SC-2","title":"A stub that gets data is named in the report","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Have the api send an audit event
# plan: {"id":"SC-2.1","kind":"cli","name":"Have the api send an audit event","cli":{"command":"envstack","args":["exec","--file","examples/envstack-modes/stack/envstack.yaml","--instance","modes","--","sh","-c","curl -fsS \"$PROOFSTACK_VAR_api_url/audit\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"sent to audit"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'exec' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'modes' \
		--arg '--' \
		--arg 'sh' \
		--arg '-c' \
		--arg 'curl -fsS "$PROOFSTACK_VAR_api_url/audit"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"sent to audit"'
}

# step: SC-2.2 Check instance modes again
# plan: {"id":"SC-2.2","kind":"cli","name":"Check instance modes again","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-modes/stack/envstack.yaml","--instance","modes"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.warnings[0].part","op":"equals","value":"audit"},{"subject":"json","path":"$.warnings[0].message","op":"contains","value":"audit runs as a stub, and something used it: api once sent it data"},{"subject":"json","path":"$.warnings[0].fix","op":"contains","value":"modes: { audit: real }"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'modes'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.warnings[0].part' equals '"audit"'
	ps_expect json '.warnings[0].message' contains '"audit runs as a stub, and something used it: api once sent it data"'
	ps_expect json '.warnings[0].fix' contains '"modes: { audit: real }"'
}

# step: SC-2.3 Stop instance modes
# plan: {"id":"SC-2.3","kind":"cli","name":"Stop instance modes","cli":{"command":"envstack","args":["down","--file","examples/envstack-modes/stack/envstack.yaml","--instance","modes"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-modes/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'modes'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

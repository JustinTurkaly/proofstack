#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Status and logs read the running instance
# plan: {"id":"SC-2","title":"Status and logs read the running instance","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Ask for the instance's status
# plan: {"id":"SC-2.1","kind":"cli","name":"Ask for the instance's status","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.running","op":"equals","value":true},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"redis"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"seed"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"hello"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.running' equals 'true'
	ps_expect json '.dependencies[0].name' equals '"redis"'
	ps_expect json '.dependencies[1].name' equals '"seed"'
	ps_expect json '.services[0].name' equals '"hello"'
}

# step: SC-2.2 Read the seed job's log
# plan: {"id":"SC-2.2","kind":"cli","name":"Read the seed job's log","cli":{"command":"envstack","args":["logs","seed","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"OK"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'logs' \
		--arg 'seed' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"OK"'
}

# step: SC-2.3 Read hello's log
# plan: {"id":"SC-2.3","kind":"cli","name":"Read hello's log","cli":{"command":"envstack","args":["logs","hello","--file","examples/envstack-up/stack/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"hello listening on 127.0.0.1:"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'logs' \
		--arg 'hello' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"hello listening on 127.0.0.1:"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

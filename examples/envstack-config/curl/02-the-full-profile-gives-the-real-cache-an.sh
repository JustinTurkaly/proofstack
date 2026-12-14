#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The full profile gives the real cache and runs the worker from its own folder
# plan: {"id":"SC-2","title":"The full profile gives the real cache and runs the worker from its own folder","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Start the full profile on instance cfgdemo
# plan: {"id":"SC-2.1","kind":"cli","name":"Start the full profile on instance cfgdemo","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo","--profile","full"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.environment","op":"equals","value":"profile full"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].mode","op":"equals","value":"real"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"console"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[1].name","op":"equals","value":"worker"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'cfgdemo' \
		--arg '--profile' \
		--arg 'full'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.environment' equals '"profile full"'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].mode' equals '"real"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.services[0].name' equals '"console"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[1].name' equals '"worker"'
	ps_expect json '.services[1].state' equals '"healthy"'
}

# step: SC-2.2 Ask the console and the worker for the config they read
# plan: {"id":"SC-2.2","kind":"cli","name":"Ask the console and the worker for the config they read","cli":{"command":"envstack","args":["exec","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo","--","sh","-c","curl -fsS \"$PROOFSTACK_VAR_console_url/config\"; curl -fsS \"$PROOFSTACK_VAR_worker_url/config\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"\"cache\":\"ok\",\"cache_addr\":\"redis://127.0.0.1:"},{"subject":"stdout","op":"contains","value":".envstack/cfgdemo/run/worker/config/worker.yaml"},{"subject":"stdout","op":"contains","value":"\"name\":\"worker\""}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'exec' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'cfgdemo' \
		--arg '--' \
		--arg 'sh' \
		--arg '-c' \
		--arg 'curl -fsS "$PROOFSTACK_VAR_console_url/config"; curl -fsS "$PROOFSTACK_VAR_worker_url/config"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"\"cache\":\"ok\",\"cache_addr\":\"redis://127.0.0.1:"'
	ps_expect stdout '' contains '".envstack/cfgdemo/run/worker/config/worker.yaml"'
	ps_expect stdout '' contains '"\"name\":\"worker\""'
}

# step: SC-2.3 Stop instance cfgdemo
# plan: {"id":"SC-2.3","kind":"cli","name":"Stop instance cfgdemo","cli":{"command":"envstack","args":["down","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'cfgdemo'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

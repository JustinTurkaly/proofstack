#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Two instances of a stack with fixed ports run side by side
# plan: {"id":"SC-1","title":"Two instances of a stack with fixed ports run side by side","covers":["REQ-1","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start instance a with free ports
# plan: {"id":"SC-1.1","kind":"cli","name":"Start instance a with free ports","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","a","--ports","auto"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.dependencies[0].url","op":"starts_with","value":"redis://127.0.0.1:"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"pinger"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].url","op":"starts_with","value":"http://127.0.0.1:"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'a' \
		--arg '--ports' \
		--arg 'auto'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.dependencies[0].url' starts_with '"redis://127.0.0.1:"'
	ps_expect json '.services[0].name' equals '"pinger"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[0].url' starts_with '"http://127.0.0.1:"'
}

# step: SC-1.2 Start instance b with free ports while a runs
# plan: {"id":"SC-1.2","kind":"cli","name":"Start instance b with free ports while a runs","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","b","--ports","auto"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.dependencies[0].url","op":"starts_with","value":"redis://127.0.0.1:"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"pinger"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].url","op":"starts_with","value":"http://127.0.0.1:"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'b' \
		--arg '--ports' \
		--arg 'auto'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].state' equals '"healthy"'
	ps_expect json '.dependencies[0].url' starts_with '"redis://127.0.0.1:"'
	ps_expect json '.services[0].name' equals '"pinger"'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[0].url' starts_with '"http://127.0.0.1:"'
}

# step: SC-1.3 Read instance b's compose override
# plan: {"id":"SC-1.3","kind":"cli","name":"Read instance b's compose override","cli":{"command":"cat","args":["examples/envstack-instances/stack/.envstack/b/compose.override.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"ports: !override"},{"subject":"stdout","op":"contains","value":"- 127.0.0.1::6379"}]}
step_3() {
	ps_cli 'cat' \
		--arg 'examples/envstack-instances/stack/.envstack/b/compose.override.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"ports: !override"'
	ps_expect stdout '' contains '"- 127.0.0.1::6379"'
}

# step: SC-1.4 List the instances
# plan: {"id":"SC-1.4","kind":"cli","name":"List the instances","cli":{"command":"envstack","args":["status","--json","--file","examples/envstack-instances/stack/envstack.yaml","--instance","a"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.instance","op":"equals","value":"a"},{"subject":"json","path":"$.running","op":"equals","value":true},{"subject":"json","path":"$.instances[0].name","op":"equals","value":"a"},{"subject":"json","path":"$.instances[0].running","op":"equals","value":true},{"subject":"json","path":"$.instances[0].auto_ports","op":"equals","value":true},{"subject":"json","path":"$.instances[1].name","op":"equals","value":"b"},{"subject":"json","path":"$.instances[1].running","op":"equals","value":true},{"subject":"json","path":"$.instances[1].auto_ports","op":"equals","value":true}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'status' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-instances/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'a'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.instance' equals '"a"'
	ps_expect json '.running' equals 'true'
	ps_expect json '.instances[0].name' equals '"a"'
	ps_expect json '.instances[0].running' equals 'true'
	ps_expect json '.instances[0].auto_ports' equals 'true'
	ps_expect json '.instances[1].name' equals '"b"'
	ps_expect json '.instances[1].running' equals 'true'
	ps_expect json '.instances[1].auto_ports' equals 'true'
}

# step: SC-1.5 Ask each instance's pinger whether its Redis answers
# plan: {"id":"SC-1.5","kind":"cli","name":"Ask each instance's pinger whether its Redis answers","cli":{"command":"sh","args":["-c","for i in a b; do envstack exec --file examples/envstack-instances/stack/envstack.yaml --instance $i -- sh -c 'echo \"$0: $(curl -fsS \"$PROOFSTACK_VAR_pinger_url/healthz\")\"' $i; done"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"a: ok, redis at 127.0.0.1:"},{"subject":"stdout","op":"contains","value":"b: ok, redis at 127.0.0.1:"}]}
step_5() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'for i in a b; do envstack exec --file examples/envstack-instances/stack/envstack.yaml --instance $i -- sh -c '\''echo "$0: $(curl -fsS "$PROOFSTACK_VAR_pinger_url/healthz")"'\'' $i; done'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"a: ok, redis at 127.0.0.1:"'
	ps_expect stdout '' contains '"b: ok, redis at 127.0.0.1:"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1
ps_run step_5 'SC-1.5' 0 0 || exit 1

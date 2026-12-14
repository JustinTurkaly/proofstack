#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Exec brings the pinned Hurl to a machine with none
# plan: {"id":"SC-1","title":"Exec brings the pinned Hurl to a machine with none","covers":["REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Check that hurl isn't on the PATH
# plan: {"id":"SC-1.1","kind":"cli","name":"Check that hurl isn't on the PATH","cli":{"command":"sh","args":["-c","command -v hurl || echo no hurl"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"no hurl"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'command -v hurl || echo no hurl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"no hurl"'
}

# step: SC-1.2 Start the hello stack as instance exec
# plan: {"id":"SC-1.2","kind":"cli","name":"Start the hello stack as instance exec","cli":{"command":"envstack","args":["--json","up","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_2() {
	ps_cli 'envstack' \
		--arg '--json' \
		--arg 'up' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-1.3 Fetch the pinned tools
# plan: {"id":"SC-1.3","kind":"cli","name":"Fetch the pinned tools","cli":{"command":"envstack","args":["--json","tools","--file","examples/envstack-up/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.tools[0].name","op":"equals","value":"hurl"},{"subject":"json","path":"$.tools[0].version","op":"equals","value":"8.0.1"},{"subject":"json","path":"$.tools[0].bin","op":"contains","value":"/tools/hurl/8.0.1/"}]}
step_3() {
	ps_cli 'envstack' \
		--arg '--json' \
		--arg 'tools' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.tools[0].name' equals '"hurl"'
	ps_expect json '.tools[0].version' equals '"8.0.1"'
	ps_expect json '.tools[0].bin' contains '"/tools/hurl/8.0.1/"'
}

# step: SC-1.4 Ask the pinned Hurl its version through exec
# plan: {"id":"SC-1.4","kind":"cli","name":"Ask the pinned Hurl its version through exec","cli":{"command":"envstack","args":["exec","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec","--","hurl","--version"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"8.0.1"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'exec' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec' \
		--arg '--' \
		--arg 'hurl' \
		--arg '--version'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"8.0.1"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

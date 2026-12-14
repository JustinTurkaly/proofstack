#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The outputs reach Proofstack and shells
# plan: {"id":"SC-2","title":"The outputs reach Proofstack and shells","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Read the instance's vars.env
# plan: {"id":"SC-2.1","kind":"cli","name":"Read the instance's vars.env","cli":{"command":"sh","args":["-c","sed 's/=.*//' examples/envstack-up/stack/.envstack/exec/vars.env | grep -v '^#' | tr '\\n' ' '"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"base_url redis_url"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'sed '\''s/=.*//'\'' examples/envstack-up/stack/.envstack/exec/vars.env | grep -v '\''^#'\'' | tr '\''\n'\'' '\'' '\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"base_url redis_url"'
}

# step: SC-2.2 Print the outputs as JSON
# plan: {"id":"SC-2.2","kind":"cli","name":"Print the outputs as JSON","cli":{"command":"envstack","args":["env","--format","json","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.base_url","op":"starts_with","value":"http://127.0.0.1:"},{"subject":"json","path":"$.redis_url","op":"starts_with","value":"redis://"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'env' \
		--arg '--format' \
		--arg 'json' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.base_url' starts_with '"http://127.0.0.1:"'
	ps_expect json '.redis_url' starts_with '"redis://"'
}

# step: SC-2.3 Print the outputs as shell exports
# plan: {"id":"SC-2.3","kind":"cli","name":"Print the outputs as shell exports","cli":{"command":"envstack","args":["env","--format","shell","--file","examples/envstack-up/stack/envstack.yaml","--instance","exec"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"export base_url='http://127.0.0.1:"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'env' \
		--arg '--format' \
		--arg 'shell' \
		--arg '--file' \
		--arg 'examples/envstack-up/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'exec'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"export base_url='\''http://127.0.0.1:"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1

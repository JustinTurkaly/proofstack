#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A renamed key warns and a file that isn't YAML is refused
# plan: {"id":"SC-3","title":"A renamed key warns and a file that isn't YAML is refused","covers":["REQ-6","REQ-7","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Plan a stack whose console sets a key its file doesn't have
# plan: {"id":"SC-3.1","kind":"cli","name":"Plan a stack whose console sets a key its file doesn't have","cli":{"command":"envstack","args":["plan","--json","--file","examples/envstack-config/stack/renamed-key.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.warnings[0].path","op":"equals","value":"$.services.console.config.set.http.listen"},{"subject":"json","path":"$.warnings[0].message","op":"contains","value":"sets http.listen, which config/console.yaml doesn't have"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'plan' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/renamed-key.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.warnings[0].path' equals '"$.services.console.config.set.http.listen"'
	ps_expect json '.warnings[0].message' contains '"sets http.listen, which config/console.yaml doesn'\''t have"'
}

# step: SC-3.2 Plan a stack whose console config is JSON
# plan: {"id":"SC-3.2","kind":"cli","name":"Plan a stack whose console config is JSON","cli":{"command":"envstack","args":["plan","--json","--file","examples/envstack-config/stack/bad-format.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"Envstack writes only .yaml and .yml config files"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'plan' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/bad-format.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"Envstack writes only .yaml and .yml config files"'
}

# step: SC-3.3 Show the console's config on an instance that never started
# plan: {"id":"SC-3.3","kind":"cli","name":"Show the console's config on an instance that never started","cli":{"command":"envstack","args":["config","show","console","--json","--file","examples/envstack-config/stack/envstack.yaml","--instance","never"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"console has no config file on instance never yet"},{"subject":"json","path":"$.error.fix","op":"contains","value":"run envstack up --instance never"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'config' \
		--arg 'show' \
		--arg 'console' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'never'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"console has no config file on instance never yet"'
	ps_expect json '.error.fix' contains '"run envstack up --instance never"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

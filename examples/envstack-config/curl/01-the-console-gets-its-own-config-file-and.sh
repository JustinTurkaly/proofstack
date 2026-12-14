#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The console gets its own config file and the committed one stays
# plan: {"id":"SC-1","title":"The console gets its own config file and the committed one stays","covers":["REQ-1","REQ-2","REQ-3","REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the console-only profile as instance cfgdemo
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the console-only profile as instance cfgdemo","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo","--profile","console-only"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.environment","op":"equals","value":"profile console-only"},{"subject":"json","path":"$.dependencies[0].name","op":"equals","value":"cache"},{"subject":"json","path":"$.dependencies[0].state","op":"equals","value":"stubbed"},{"subject":"json","path":"$.dependencies[1].name","op":"equals","value":"platforms"},{"subject":"json","path":"$.dependencies[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[0].name","op":"equals","value":"console"},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'cfgdemo' \
		--arg '--profile' \
		--arg 'console-only'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.environment' equals '"profile console-only"'
	ps_expect json '.dependencies[0].name' equals '"cache"'
	ps_expect json '.dependencies[0].state' equals '"stubbed"'
	ps_expect json '.dependencies[1].name' equals '"platforms"'
	ps_expect json '.dependencies[1].state' equals '"healthy"'
	ps_expect json '.services[0].name' equals '"console"'
	ps_expect json '.services[0].state' equals '"healthy"'
}

# step: SC-1.2 Ask the console for the config it read
# plan: {"id":"SC-1.2","kind":"cli","name":"Ask the console for the config it read","cli":{"command":"envstack","args":["exec","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo","--","sh","-c","curl -fsS \"$PROOFSTACK_VAR_console_url/config\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":".envstack/cfgdemo/config/console/console.yaml"},{"subject":"stdout","op":"contains","value":"\"cache\":\"off\""},{"subject":"stdout","op":"contains","value":"\"cache_addr\":\"localhost:6379\""},{"subject":"stdout","op":"contains","value":"\"platforms_url\":\"http://127.0.0.1:"}]}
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
		--arg 'curl -fsS "$PROOFSTACK_VAR_console_url/config"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '".envstack/cfgdemo/config/console/console.yaml"'
	ps_expect stdout '' contains '"\"cache\":\"off\""'
	ps_expect stdout '' contains '"\"cache_addr\":\"localhost:6379\""'
	ps_expect stdout '' contains '"\"platforms_url\":\"http://127.0.0.1:"'
}

# step: SC-1.3 Show the console's config file and its diff
# plan: {"id":"SC-1.3","kind":"cli","name":"Show the console's config file and its diff","cli":{"command":"envstack","args":["config","show","console","--diff","--json","--file","examples/envstack-config/stack/envstack.yaml","--instance","cfgdemo"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.service","op":"equals","value":"console"},{"subject":"json","path":"$.from","op":"equals","value":"config/console.yaml"},{"subject":"json","path":"$.file","op":"equals","value":".envstack/cfgdemo/config/console/console.yaml"},{"subject":"json","path":"$.generated","op":"starts_with","value":"# Written by envstack for stack config, instance cfgdemo (profile console-only)."},{"subject":"json","path":"$.generated","op":"contains","value":"addr: \"127.0.0.1:"},{"subject":"json","path":"$.generated","op":"contains","value":"# the address it listens on"},{"subject":"json","path":"$.diff","op":"contains","value":"-  url: \"https://platforms.example.invalid\""},{"subject":"json","path":"$.diff","op":"contains","value":"+  url: \"http://127.0.0.1:"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'config' \
		--arg 'show' \
		--arg 'console' \
		--arg '--diff' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-config/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'cfgdemo'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.service' equals '"console"'
	ps_expect json '.from' equals '"config/console.yaml"'
	ps_expect json '.file' equals '".envstack/cfgdemo/config/console/console.yaml"'
	ps_expect json '.generated' starts_with '"# Written by envstack for stack config, instance cfgdemo (profile console-only)."'
	ps_expect json '.generated' contains '"addr: \"127.0.0.1:"'
	ps_expect json '.generated' contains '"# the address it listens on"'
	ps_expect json '.diff' contains '"-  url: \"https://platforms.example.invalid\""'
	ps_expect json '.diff' contains '"+  url: \"http://127.0.0.1:"'
}

# step: SC-1.4 Read the committed config file
# plan: {"id":"SC-1.4","kind":"cli","name":"Read the committed config file","cli":{"command":"cat","args":["examples/envstack-config/stack/config/console.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"addr: \"127.0.0.1:8080\""},{"subject":"stdout","op":"contains","value":"enabled: true"},{"subject":"stdout","op":"contains","value":"platforms.example.invalid"},{"subject":"stdout","op":"starts_with","value":"# Console settings for a laptop."}]}
step_4() {
	ps_cli 'cat' \
		--arg 'examples/envstack-config/stack/config/console.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"addr: \"127.0.0.1:8080\""'
	ps_expect stdout '' contains '"enabled: true"'
	ps_expect stdout '' contains '"platforms.example.invalid"'
	ps_expect stdout '' starts_with '"# Console settings for a laptop."'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

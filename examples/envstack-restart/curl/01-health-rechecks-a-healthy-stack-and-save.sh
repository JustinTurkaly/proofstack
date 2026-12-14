#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Health rechecks a healthy stack and saves the report
# plan: {"id":"SC-1","title":"Health rechecks a healthy stack and saves the report","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the probe stack as instance again
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the probe stack as instance again","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-1.2 Check it again with health
# plan: {"id":"SC-1.2","kind":"cli","name":"Check it again with health","cli":{"command":"envstack","args":["health","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.services[0].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.services[1].state","op":"equals","value":"healthy"},{"subject":"json","path":"$.surfaces[0].state","op":"equals","value":"healthy"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'health' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.services[0].state' equals '"healthy"'
	ps_expect json '.services[1].state' equals '"healthy"'
	ps_expect json '.surfaces[0].state' equals '"healthy"'
}

# step: SC-1.3 Read the report health saved
# plan: {"id":"SC-1.3","kind":"cli","name":"Read the report health saved","cli":{"command":"cat","args":["examples/envstack-health/stack/.envstack/again/report.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.schema","op":"equals","value":"envstack.report/v1"},{"subject":"json","path":"$.healthy","op":"equals","value":true}]}
step_3() {
	ps_cli 'cat' \
		--arg 'examples/envstack-health/stack/.envstack/again/report.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.schema' equals '"envstack.report/v1"'
	ps_expect json '.healthy' equals 'true'
}

# step: SC-1.4 Read api's log, which shows it started once
# plan: {"id":"SC-1.4","kind":"cli","name":"Read api's log, which shows it started once","cli":{"command":"envstack","args":["logs","api","--json","--file","examples/envstack-health/stack/envstack.yaml","--instance","again"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.lines","op":"count","value":1},{"subject":"json","path":"$.lines[0]","op":"contains","value":"pinger listening"}]}
step_4() {
	ps_cli 'envstack' \
		--arg 'logs' \
		--arg 'api' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-health/stack/envstack.yaml' \
		--arg '--instance' \
		--arg 'again'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.lines' count '1'
	ps_expect json '.lines[0]' contains '"pinger listening"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

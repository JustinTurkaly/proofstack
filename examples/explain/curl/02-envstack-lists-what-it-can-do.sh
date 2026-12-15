#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Envstack lists what it can do
# plan: {"id":"SC-2","title":"Envstack lists what it can do","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run envstack explain as JSON
# plan: {"id":"SC-2.1","kind":"cli","name":"Run envstack explain as JSON","cli":{"command":"bash","args":["-c","set -o pipefail; envstack explain --json | jq -r '.tool, (.count == ([.areas[].capabilities[]] | length)), ([.areas[].capabilities[] | select(.command == \"data load\")][0].mcp_tool)'"]},"expect":[{"subject":"stdout","op":"equals","value":"envstack\ntrue\ndata_load\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack explain --json | jq -r '\''.tool, (.count == ([.areas[].capabilities[]] | length)), ([.areas[].capabilities[] | select(.command == "data load")][0].mcp_tool)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"envstack\ntrue\ndata_load\n"'
}

# step: SC-2.2 Run envstack explain as text
# plan: {"id":"SC-2.2","kind":"cli","name":"Run envstack explain as text","cli":{"command":"envstack","args":["explain"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"Data: reset, seed and read every store the same way"},{"subject":"stdout","op":"contains","value":"  envstack up --driver auto|docker|native"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'explain'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"Data: reset, seed and read every store the same way"'
	ps_expect stdout '' contains '"  envstack up --driver auto|docker|native"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

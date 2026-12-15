#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Proofstack lists what it can do
# plan: {"id":"SC-1","title":"Proofstack lists what it can do","covers":["REQ-1","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run proofstack explain as JSON
# plan: {"id":"SC-1.1","kind":"cli","name":"Run proofstack explain as JSON","cli":{"command":"proofstack","args":["explain","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.tool","op":"equals","value":"proofstack"},{"subject":"json","path":"$.count","op":"at_least","value":30},{"subject":"json","path":"$.areas[0].area","op":"equals","value":"Where things stand"},{"subject":"json","path":"$.areas[0].capabilities[0].usage","op":"equals","value":"proofstack status [DIR]"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'explain' \
		--arg '--json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.tool' equals '"proofstack"'
	ps_expect json '.count' at_least '30'
	ps_expect json '.areas[0].area' equals '"Where things stand"'
	ps_expect json '.areas[0].capabilities[0].usage' equals '"proofstack status [DIR]"'
}

# step: SC-1.2 Check the count, blanks and MCP tools
# plan: {"id":"SC-1.2","kind":"cli","name":"Check the count, blanks and MCP tools","cli":{"command":"bash","args":["-c","set -o pipefail; proofstack explain --json | jq -r '(.count == ([.areas[].capabilities[]] | length)), ([.areas[].capabilities[] | select(.about == \"\" or .usage == \"\" or .command == \"\")] | length), ([.areas[].capabilities[] | select(.command == \"lock check\")][0].mcp_tool)'"]},"expect":[{"subject":"stdout","op":"equals","value":"true\n0\nlock_check\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; proofstack explain --json | jq -r '\''(.count == ([.areas[].capabilities[]] | length)), ([.areas[].capabilities[] | select(.about == "" or .usage == "" or .command == "")] | length), ([.areas[].capabilities[] | select(.command == "lock check")][0].mcp_tool)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"true\n0\nlock_check\n"'
}

# step: SC-1.3 Run proofstack explain as text
# plan: {"id":"SC-1.3","kind":"cli","name":"Run proofstack explain as text","cli":{"command":"proofstack","args":["explain"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"Running and evidence: run the tests and show a reviewer what happened\n  proofstack run"},{"subject":"stdout","op":"contains","value":"  proofstack mutate --src"},{"subject":"stdout","op":"contains","value":"envstack explain: what Envstack can do"}]}
step_3() {
	ps_cli 'proofstack' \
		--arg 'explain'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"Running and evidence: run the tests and show a reviewer what happened\n  proofstack run"'
	ps_expect stdout '' contains '"  proofstack mutate --src"'
	ps_expect stdout '' contains '"envstack explain: what Envstack can do"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

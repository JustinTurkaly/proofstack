#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 The plugin ships the hook
# plan: {"id":"SC-5","title":"The plugin ships the hook","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the plugin's SessionStart hook
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the plugin's SessionStart hook","cli":{"command":"jq","args":["-c","[.hooks.SessionStart[].hooks[] | {type, script: (.command | contains(\"hooks/session-start.sh\")), timeout: (.timeout >= 60)}]","agents/claude-code/hooks/hooks.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"[{\"type\":\"command\",\"script\":true,\"timeout\":true}]\n"}]}
step_1() {
	ps_cli 'jq' \
		--arg '-c' \
		--arg '[.hooks.SessionStart[].hooks[] | {type, script: (.command | contains("hooks/session-start.sh")), timeout: (.timeout >= 60)}]' \
		--arg 'agents/claude-code/hooks/hooks.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"[{\"type\":\"command\",\"script\":true,\"timeout\":true}]\n"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

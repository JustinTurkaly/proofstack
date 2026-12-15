#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 The skill and the MCP tool
# plan: {"id":"SC-5","title":"The skill and the MCP tool","covers":["REQ-6","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Read the explain skill
# plan: {"id":"SC-5.1","kind":"cli","name":"Read the explain skill","cli":{"command":"bash","args":["-c","set -o pipefail; head -4 agents/claude-code/skills/explain/SKILL.md; grep -c -e '^   proofstack explain --json$' -e '^   envstack explain --json$' agents/claude-code/skills/explain/SKILL.md"]},"expect":[{"subject":"stdout","op":"contains","value":"name: explain\n"},{"subject":"stdout","op":"contains","value":"allowed-tools: Bash(proofstack:*), Bash(envstack:*)\n"},{"subject":"stdout","op":"contains","value":"\n2\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; head -4 agents/claude-code/skills/explain/SKILL.md; grep -c -e '\''^   proofstack explain --json$'\'' -e '\''^   envstack explain --json$'\'' agents/claude-code/skills/explain/SKILL.md'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' contains '"name: explain\n"'
	ps_expect stdout '' contains '"allowed-tools: Bash(proofstack:*), Bash(envstack:*)\n"'
	ps_expect stdout '' contains '"\n2\n"'
}

# step: SC-5.2 Call the explain tool on envstack mcp
# plan: {"id":"SC-5.2","kind":"cli","name":"Call the explain tool on envstack mcp","cli":{"command":"bash","args":["-c","set -o pipefail; printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"explain\",\"arguments\":{\"topic\":\"native\"}}}' | envstack mcp | jq -r '.result.content[0].text | fromjson | .topic, .count'"]},"expect":[{"subject":"stdout","op":"equals","value":"native\n2\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; printf '\''%s\n'\'' '\''{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"explain","arguments":{"topic":"native"}}}'\'' | envstack mcp | jq -r '\''.result.content[0].text | fromjson | .topic, .count'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"native\n2\n"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

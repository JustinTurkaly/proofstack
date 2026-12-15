#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 An MCP session brings a stack up and reads its report
# plan: {"id":"SC-6","title":"An MCP session brings a stack up and reads its report","covers":["REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Call up, health and down over stdio
# plan: {"id":"SC-6.1","kind":"cli","name":"Call up, health and down over stdio","cli":{"command":"bash","args":["-c","set -o pipefail; cd examples/envstack-init/mcp && printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}' '{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"up\",\"arguments\":{\"instance\":\"mcp-demo\"}}}' '{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"health\",\"arguments\":{\"instance\":\"mcp-demo\"}}}' '{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"tools/call\",\"params\":{\"name\":\"down\",\"arguments\":{\"instance\":\"mcp-demo\"}}}' | envstack mcp 2>/dev/null | jq -c 'select(.id > 1) | .result | [.isError, (.content[0].text | fromjson | {healthy, services: [.services[]?.state], surfaces: [.surfaces[]?.state], stopped: .stopped_services})]'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"[false,{\"healthy\":true,\"services\":[\"healthy\"],\"surfaces\":[\"healthy\"],\"stopped\":null}]"},{"subject":"stdout","op":"contains","value":"\"stopped\":[\"files\"]"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; cd examples/envstack-init/mcp && printf '\''%s\n'\'' '\''{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'\'' '\''{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"up","arguments":{"instance":"mcp-demo"}}}'\'' '\''{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"health","arguments":{"instance":"mcp-demo"}}}'\'' '\''{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"down","arguments":{"instance":"mcp-demo"}}}'\'' | envstack mcp 2>/dev/null | jq -c '\''select(.id > 1) | .result | [.isError, (.content[0].text | fromjson | {healthy, services: [.services[]?.state], surfaces: [.surfaces[]?.state], stopped: .stopped_services})]'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"[false,{\"healthy\":true,\"services\":[\"healthy\"],\"surfaces\":[\"healthy\"],\"stopped\":null}]"'
	ps_expect stdout '' contains '"\"stopped\":[\"files\"]"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1

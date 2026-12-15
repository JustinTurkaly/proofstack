#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A plugin that answers wrongly is named with its first mismatch
# plan: {"id":"SC-2","title":"A plugin that answers wrongly is named with its first mismatch","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run conformance against the broken plugin
# plan: {"id":"SC-2.1","kind":"cli","name":"Run conformance against the broken plugin","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","PATH=$PWD/examples/store-plugins/broken:$PATH envstack conformance store broken --url broken://nowhere; echo \"exit=$?\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"failed  SP-1"},{"subject":"stdout","op":"contains","value":"store plugin envstack-store-broken describe"},{"subject":"stdout","op":"contains","value":"unknown field \"color\""},{"subject":"stdout","op":"contains","value":"skipped SP-7"},{"subject":"stdout","op":"contains","value":"exit=1"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'PATH=$PWD/examples/store-plugins/broken:$PATH envstack conformance store broken --url broken://nowhere; echo "exit=$?"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"failed  SP-1"'
	ps_expect stdout '' contains '"store plugin envstack-store-broken describe"'
	ps_expect stdout '' contains '"unknown field \"color\""'
	ps_expect stdout '' contains '"skipped SP-7"'
	ps_expect stdout '' contains '"exit=1"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

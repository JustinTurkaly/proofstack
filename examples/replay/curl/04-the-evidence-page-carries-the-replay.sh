#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 The evidence page carries the replay
# plan: {"id":"SC-4","title":"The evidence page carries the replay","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Look for the replay in the evidence page
# plan: {"id":"SC-4.1","kind":"cli","name":"Look for the replay in the evidence page","cli":{"command":"sh","args":["-c","grep -c 'class=\"pane rp\" data-step=' /tmp/replay-demo/evidence.html && grep -q 'data-step=\"SC-1.1\"' /tmp/replay-demo/evidence.html && grep -q 'id=\"ps-replays\"' /tmp/replay-demo/evidence.html && echo has-replay"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"has-replay"},{"subject":"stdout","op":"starts_with","value":"3"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -c '\''class="pane rp" data-step='\'' /tmp/replay-demo/evidence.html && grep -q '\''data-step="SC-1.1"'\'' /tmp/replay-demo/evidence.html && grep -q '\''id="ps-replays"'\'' /tmp/replay-demo/evidence.html && echo has-replay'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"has-replay"'
	ps_expect stdout '' starts_with '"3"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 The README shows a real up from empty to healthy
# plan: {"id":"SC-5","title":"The README shows a real up from empty to healthy","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Find the GIF in the README and the script that records it
# plan: {"id":"SC-5.1","kind":"cli","name":"Find the GIF in the README and the script that records it","cli":{"command":"bash","args":["-c","set -o pipefail; grep -c '(docs/envstack.gif)' README.md; head -c 6 docs/envstack.gif; echo; grep -c '^step envstack up$' tools/gif/record-envstack.sh"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"1\nGIF89a\n1\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; grep -c '\''(docs/envstack.gif)'\'' README.md; head -c 6 docs/envstack.gif; echo; grep -c '\''^step envstack up$'\'' tools/gif/record-envstack.sh'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"1\nGIF89a\n1\n"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

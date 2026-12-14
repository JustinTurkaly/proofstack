#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A different Hurl on the PATH is passed over
# plan: {"id":"SC-4","title":"A different Hurl on the PATH is passed over","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run hurl --version through exec with a hurl 7.0.0 first on the PATH
# plan: {"id":"SC-4.1","kind":"cli","name":"Run hurl --version through exec with a hurl 7.0.0 first on the PATH","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && printf '#!/bin/sh\\necho hurl 7.0.0\\n' > \"$d/hurl\" && chmod +x \"$d/hurl\" && PATH=\"$d:$PATH\" envstack exec --file examples/envstack-up/stack/envstack.yaml --instance exec -- hurl --version"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"8.0.1"},{"subject":"stderr","op":"contains","value":"using pinned hurl 8.0.1, not hurl 7.0.0"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && printf '\''#!/bin/sh\necho hurl 7.0.0\n'\'' > "$d/hurl" && chmod +x "$d/hurl" && PATH="$d:$PATH" envstack exec --file examples/envstack-up/stack/envstack.yaml --instance exec -- hurl --version'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"8.0.1"'
	ps_expect stderr '' contains '"using pinned hurl 8.0.1, not hurl 7.0.0"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

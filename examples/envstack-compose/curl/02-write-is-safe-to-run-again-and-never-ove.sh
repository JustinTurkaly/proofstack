#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Write is safe to run again and never overwrites an edit
# plan: {"id":"SC-2","title":"Write is safe to run again and never overwrites an edit","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Write twice
# plan: {"id":"SC-2.1","kind":"cli","name":"Write twice","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml \"$d/\"; f=\"$d/envstack.yaml\"; envstack compose write --json --file \"$f\" | jq -r .result; envstack compose write --json --file \"$f\" | jq -r .result"]},"expect":[{"subject":"stdout","op":"equals","value":"written\nunchanged\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml "$d/"; f="$d/envstack.yaml"; envstack compose write --json --file "$f" | jq -r .result; envstack compose write --json --file "$f" | jq -r .result'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"written\nunchanged\n"'
}

# step: SC-2.2 Edit by hand, then write
# plan: {"id":"SC-2.2","kind":"cli","name":"Edit by hand, then write","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml \"$d/\"; f=\"$d/envstack.yaml\"; envstack compose write --file \"$f\" >/dev/null; echo \"# mine\" >> \"$d/compose.envstack.yaml\"; set +e; envstack compose write --file \"$f\" >/dev/null 2>\"$d/err\"; echo \"exit $?\"; tail -1 \"$d/compose.envstack.yaml\"; grep -c \"compose eject\" \"$d/err\""]},"expect":[{"subject":"stdout","op":"equals","value":"exit 2\n# mine\n1\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml "$d/"; f="$d/envstack.yaml"; envstack compose write --file "$f" >/dev/null; echo "# mine" >> "$d/compose.envstack.yaml"; set +e; envstack compose write --file "$f" >/dev/null 2>"$d/err"; echo "exit $?"; tail -1 "$d/compose.envstack.yaml"; grep -c "compose eject" "$d/err"'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"exit 2\n# mine\n1\n"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

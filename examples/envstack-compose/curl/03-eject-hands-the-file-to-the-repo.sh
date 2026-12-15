#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Eject hands the file to the repo
# plan: {"id":"SC-3","title":"Eject hands the file to the repo","covers":["REQ-4","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Eject, then read both files
# plan: {"id":"SC-3.1","kind":"cli","name":"Eject, then read both files","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml \"$d/\"; f=\"$d/envstack.yaml\"; envstack compose eject --json --file \"$f\" | jq -c .trimmed; grep -c \"^compose: compose.envstack.yaml$\" \"$f\"; grep -c \"preset:\\|image:\" \"$f\" || true; grep -c \"envstack-body-sha256\" \"$d/compose.envstack.yaml\" || true"]},"expect":[{"subject":"stdout","op":"equals","value":"[\"db\",\"cache\",\"payments\"]\n1\n0\n0\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml "$d/"; f="$d/envstack.yaml"; envstack compose eject --json --file "$f" | jq -c .trimmed; grep -c "^compose: compose.envstack.yaml$" "$f"; grep -c "preset:\|image:" "$f" || true; grep -c "envstack-body-sha256" "$d/compose.envstack.yaml" || true'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"[\"db\",\"cache\",\"payments\"]\n1\n0\n0\n"'
}

# step: SC-3.2 Show after eject
# plan: {"id":"SC-3.2","kind":"cli","name":"Show after eject","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml \"$d/\"; f=\"$d/envstack.yaml\"; envstack compose eject --file \"$f\" >/dev/null; set +e; envstack compose show --file \"$f\" >/dev/null 2>\"$d/err\"; echo \"exit $?\"; grep -c \"names its own compose file\" \"$d/err\""]},"expect":[{"subject":"stdout","op":"equals","value":"exit 2\n1\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d); cp examples/envstack-compose/stack/envstack.yaml "$d/"; f="$d/envstack.yaml"; envstack compose eject --file "$f" >/dev/null; set +e; envstack compose show --file "$f" >/dev/null 2>"$d/err"; echo "exit $?"; grep -c "names its own compose file" "$d/err"'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"exit 2\n1\n"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

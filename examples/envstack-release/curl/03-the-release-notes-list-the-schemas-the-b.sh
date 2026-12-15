#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The release notes list the schemas the binary speaks
# plan: {"id":"SC-3","title":"The release notes list the schemas the binary speaks","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Compare the release header with envstack version
# plan: {"id":"SC-3.1","kind":"cli","name":"Compare the release header with envstack version","cli":{"command":"bash","args":["-c","set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C \"$t\" envstack && diff <(grep -o 'envstack\\.[a-z]*/v[0-9]*' .goreleaser.yaml | sort -u) <(\"$t/envstack\" --json version | jq -r '.schemas[]' | sort) && echo same"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"same\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C "$t" envstack && diff <(grep -o '\''envstack\.[a-z]*/v[0-9]*'\'' .goreleaser.yaml | sort -u) <("$t/envstack" --json version | jq -r '\''.schemas[]'\'' | sort) && echo same'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"same\n"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1

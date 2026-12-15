#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A v tag opens a draft release
# plan: {"id":"SC-4","title":"A v tag opens a draft release","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Read the release workflow and the draft setting
# plan: {"id":"SC-4.1","kind":"cli","name":"Read the release workflow and the draft setting","cli":{"command":"bash","args":["-c","set -o pipefail; grep -c 'tags: \\[\"v\\*\"\\]' .github/workflows/release.yml; grep -c '^  draft: true' .goreleaser.yaml; grep -c 'args: release --clean' .github/workflows/release.yml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"1\n1\n1\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; grep -c '\''tags: \["v\*"\]'\'' .github/workflows/release.yml; grep -c '\''^  draft: true'\'' .goreleaser.yaml; grep -c '\''args: release --clean'\'' .github/workflows/release.yml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"1\n1\n1\n"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

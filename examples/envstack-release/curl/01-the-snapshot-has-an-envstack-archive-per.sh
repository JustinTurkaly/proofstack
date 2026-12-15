#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The snapshot has an envstack archive per platform, with checksums
# plan: {"id":"SC-1","title":"The snapshot has an envstack archive per platform, with checksums","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 List the envstack archives, macOS and Linux only
# plan: {"id":"SC-1.1","kind":"cli","name":"List the envstack archives, macOS and Linux only","cli":{"command":"bash","args":["-c","set -o pipefail; for p in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do ls dist/envstack_*_$p.tar.gz > /dev/null && echo $p; done; find dist -name 'envstack_*windows*' | wc -l"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"darwin_amd64\ndarwin_arm64\nlinux_amd64\nlinux_arm64\n0\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; for p in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do ls dist/envstack_*_$p.tar.gz > /dev/null && echo $p; done; find dist -name '\''envstack_*windows*'\'' | wc -l'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"darwin_amd64\ndarwin_arm64\nlinux_amd64\nlinux_arm64\n0\n"'
}

# step: SC-1.2 Check the envstack archives against checksums.txt
# plan: {"id":"SC-1.2","kind":"cli","name":"Check the envstack archives against checksums.txt","cli":{"command":"bash","args":["-c","set -o pipefail; cd dist && sha256sum -c checksums.txt | grep -c '^envstack_.*: OK$'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"4\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; cd dist && sha256sum -c checksums.txt | grep -c '\''^envstack_.*: OK$'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"4\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

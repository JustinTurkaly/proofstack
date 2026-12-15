#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The released binary names its version and schemas
# plan: {"id":"SC-2","title":"The released binary names its version and schemas","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Unpack the Linux archive and print its version
# plan: {"id":"SC-2.1","kind":"cli","name":"Unpack the Linux archive and print its version","cli":{"command":"bash","args":["-c","set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C \"$t\" envstack && \"$t/envstack\" version"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"-SNAPSHOT-"},{"subject":"stdout","op":"contains","value":"schemas: envstack.stack/v1, envstack.report/v1, envstack.factory/v1, envstack.dataset/v1"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C "$t" envstack && "$t/envstack" version'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"-SNAPSHOT-"'
	ps_expect stdout '' contains '"schemas: envstack.stack/v1, envstack.report/v1, envstack.factory/v1, envstack.dataset/v1"'
}

# step: SC-2.2 Print the version as JSON
# plan: {"id":"SC-2.2","kind":"cli","name":"Print the version as JSON","cli":{"command":"bash","args":["-c","set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C \"$t\" envstack && \"$t/envstack\" --json version"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.schemas.stack","op":"equals","value":"envstack.stack/v1"},{"subject":"json","path":"$.schemas.report","op":"equals","value":"envstack.report/v1"},{"subject":"json","path":"$.commit","op":"exists"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; t=$(mktemp -d) && tar -xzf dist/envstack_*_linux_amd64.tar.gz -C "$t" envstack && "$t/envstack" --json version'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.schemas.stack' equals '"envstack.stack/v1"'
	ps_expect json '.schemas.report' equals '"envstack.report/v1"'
	ps_expect json '.commit' exists
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 Docker is not installed
# plan: {"id":"SC-6","title":"Docker is not installed","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Start the hello stack with no docker on PATH
# plan: {"id":"SC-6.1","kind":"cli","name":"Start the hello stack with no docker on PATH","cli":{"command":"bash","args":["-c","e=$(command -v envstack); PATH=/nonexistent exec \"$e\" up --json --file examples/envstack-up/stack/envstack.yaml --instance nodocker"]},"expect":[{"subject":"exit_code","op":"equals","value":3},{"subject":"json","path":"$.error.message","op":"contains","value":"docker"},{"subject":"json","path":"$.error.fix","op":"contains","value":"nstall"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'e=$(command -v envstack); PATH=/nonexistent exec "$e" up --json --file examples/envstack-up/stack/envstack.yaml --instance nodocker'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '3'
	ps_expect json '.error.message' contains '"docker"'
	ps_expect json '.error.fix' contains '"nstall"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1

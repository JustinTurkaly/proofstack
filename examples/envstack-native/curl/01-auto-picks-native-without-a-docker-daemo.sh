#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Auto picks native without a Docker daemon and docker with one
# plan: {"id":"SC-1","title":"Auto picks native without a Docker daemon and docker with one","covers":["REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Dry run with no Docker daemon answering
# plan: {"id":"SC-1.1","kind":"cli","name":"Dry run with no Docker daemon answering","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","examples/envstack-native/stack/envstack.yaml"],"env":[{"name":"DOCKER_HOST","value":"unix:///nonexistent/docker.sock"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.driver.name","op":"equals","value":"native"},{"subject":"json","path":"$.driver.reason","op":"equals","value":"the Docker daemon isn't answering, and every dependency has a native: block"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-native/stack/envstack.yaml' \
		--env 'DOCKER_HOST=unix:///nonexistent/docker.sock'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.driver.name' equals '"native"'
	ps_expect json '.driver.reason' equals '"the Docker daemon isn'\''t answering, and every dependency has a native: block"'
}

# step: SC-1.2 Dry run with a docker command that answers
# plan: {"id":"SC-1.2","kind":"cli","name":"Dry run with a docker command that answers","cli":{"command":"bash","args":["-c","set -o pipefail; PATH=\"$PWD/examples/envstack-native/stack/fakebin:$PATH\" envstack up --dry-run --json --file examples/envstack-native/stack/envstack.yaml | jq -c .driver"]},"expect":[{"subject":"stdout","op":"equals","value":"{\"name\":\"docker\",\"reason\":\"the Docker daemon answers\"}\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; PATH="$PWD/examples/envstack-native/stack/fakebin:$PATH" envstack up --dry-run --json --file examples/envstack-native/stack/envstack.yaml | jq -c .driver'
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"{\"name\":\"docker\",\"reason\":\"the Docker daemon answers\"}\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The first up runs Postgres and WireMock from recipes
# plan: {"id":"SC-1","title":"The first up runs Postgres and WireMock from recipes","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Bring the stack up with an empty cache
# plan: {"id":"SC-1.1","kind":"cli","name":"Bring the stack up with an empty cache","cli":{"command":"bash","args":["-c","set -o pipefail; rm -rf /tmp/envstack-recipes-cache; ENVSTACK_CACHE=/tmp/envstack-recipes-cache envstack up --json --driver native --file examples/envstack-recipes/stack/envstack.yaml | jq -c 'if .driver.tools then [.healthy, .driver.name, ([.driver.tools[] | [.part, .tool, .source]] | sort)] else . end'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"[true,\"native\",[[\"db\",\"postgres\",\"system\"],[\"mocks\",\"java\",\"system\"],[\"mocks\",\"wiremock\",\"fetched\"]]]\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; rm -rf /tmp/envstack-recipes-cache; ENVSTACK_CACHE=/tmp/envstack-recipes-cache envstack up --json --driver native --file examples/envstack-recipes/stack/envstack.yaml | jq -c '\''if .driver.tools then [.healthy, .driver.name, ([.driver.tools[] | [.part, .tool, .source]] | sort)] else . end'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"[true,\"native\",[[\"db\",\"postgres\",\"system\"],[\"mocks\",\"java\",\"system\"],[\"mocks\",\"wiremock\",\"fetched\"]]]\n"'
}

# step: SC-1.2 Ask the Go service whether it reaches both
# plan: {"id":"SC-1.2","kind":"cli","name":"Ask the Go service whether it reaches both","cli":{"command":"bash","args":["-c","set -o pipefail; curl -fsS \"$(envstack status --json --file examples/envstack-recipes/stack/envstack.yaml | jq -r '.services[] | select(.name == \"notes\") | .url')/health\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"db reachable, mocks say pong\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; curl -fsS "$(envstack status --json --file examples/envstack-recipes/stack/envstack.yaml | jq -r '\''.services[] | select(.name == "notes") | .url'\'')/health"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"db reachable, mocks say pong\n"'
}

# step: SC-1.3 Take the stack down
# plan: {"id":"SC-1.3","kind":"cli","name":"Take the stack down","cli":{"command":"bash","args":["-c","envstack down --file examples/envstack-recipes/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-recipes/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

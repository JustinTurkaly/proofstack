#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Show prints the generated file
# plan: {"id":"SC-1","title":"Show prints the generated file","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Show the generated file as JSON
# plan: {"id":"SC-1.1","kind":"cli","name":"Show the generated file as JSON","cli":{"command":"envstack","args":["compose","show","--json","--file","examples/envstack-compose/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.path","op":"equals","value":"compose.envstack.yaml"},{"subject":"json","path":"$.content","op":"contains","value":"image: postgres:16-alpine"},{"subject":"json","path":"$.content","op":"contains","value":"image: redis:7.4"},{"subject":"json","path":"$.content","op":"contains","value":"image: wiremock/wiremock:3.9.1"},{"subject":"json","path":"$.content","op":"contains","value":"pg_isready"},{"subject":"json","path":"$.content","op":"contains","value":"db-data:/var/lib/postgresql/data"},{"subject":"json","path":"$.content","op":"contains","value":"# envstack-stack-sha256: "},{"subject":"json","path":"$.content","op":"contains","value":"# envstack-body-sha256: "}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'compose' \
		--arg 'show' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-compose/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.path' equals '"compose.envstack.yaml"'
	ps_expect json '.content' contains '"image: postgres:16-alpine"'
	ps_expect json '.content' contains '"image: redis:7.4"'
	ps_expect json '.content' contains '"image: wiremock/wiremock:3.9.1"'
	ps_expect json '.content' contains '"pg_isready"'
	ps_expect json '.content' contains '"db-data:/var/lib/postgresql/data"'
	ps_expect json '.content' contains '"# envstack-stack-sha256: "'
	ps_expect json '.content' contains '"# envstack-body-sha256: "'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

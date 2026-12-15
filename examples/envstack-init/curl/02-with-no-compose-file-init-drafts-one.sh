#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 With no compose file init drafts one
# plan: {"id":"SC-2","title":"With no compose file init drafts one","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Draft the notes repo, which has no compose file
# plan: {"id":"SC-2.1","kind":"cli","name":"Draft the notes repo, which has no compose file","cli":{"command":"envstack","args":["init","--dry-run","--json","--dir","examples/envstack-init/repos/notes"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.new_compose","op":"equals","value":true},{"subject":"json","path":"$.compose","op":"contains","value":"image: postgres:17-alpine"},{"subject":"json","path":"$.compose","op":"contains","value":"pg_isready"},{"subject":"json","path":"$.compose","op":"contains","value":"redis-cli, ping"},{"subject":"json","path":"$.draft","op":"contains","value":"compose: compose.yaml"},{"subject":"json","path":"$.draft","op":"contains","value":"DATABASE_URL: ${postgres.url}"},{"subject":"json","path":"$.draft","op":"contains","value":"CACHE_URL: ${redis.url}"},{"subject":"json","path":"$.draft","op":"contains","value":"PORT: ${port}"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'init' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--dir' \
		--arg 'examples/envstack-init/repos/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.new_compose' equals 'true'
	ps_expect json '.compose' contains '"image: postgres:17-alpine"'
	ps_expect json '.compose' contains '"pg_isready"'
	ps_expect json '.compose' contains '"redis-cli, ping"'
	ps_expect json '.draft' contains '"compose: compose.yaml"'
	ps_expect json '.draft' contains '"DATABASE_URL: ${postgres.url}"'
	ps_expect json '.draft' contains '"CACHE_URL: ${redis.url}"'
	ps_expect json '.draft' contains '"PORT: ${port}"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

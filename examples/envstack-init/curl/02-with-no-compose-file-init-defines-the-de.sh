#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 With no compose file init defines the dependencies itself
# plan: {"id":"SC-2","title":"With no compose file init defines the dependencies itself","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Draft the notes repo, which has no compose file
# plan: {"id":"SC-2.1","kind":"cli","name":"Draft the notes repo, which has no compose file","cli":{"command":"envstack","args":["init","--dry-run","--json","--dir","examples/envstack-init/repos/notes"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.generated","op":"equals","value":true},{"subject":"json","path":"$.draft","op":"contains","value":"preset: postgres"},{"subject":"json","path":"$.draft","op":"contains","value":"POSTGRES_PASSWORD: app"},{"subject":"json","path":"$.draft","op":"contains","value":"preset: redis"},{"subject":"json","path":"$.draft","op":"contains","value":"DATABASE_URL: ${postgres.url}"},{"subject":"json","path":"$.draft","op":"contains","value":"CACHE_URL: ${redis.url}"},{"subject":"json","path":"$.draft","op":"contains","value":"PORT: ${port}"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'init' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--dir' \
		--arg 'examples/envstack-init/repos/notes'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.generated' equals 'true'
	ps_expect json '.draft' contains '"preset: postgres"'
	ps_expect json '.draft' contains '"POSTGRES_PASSWORD: app"'
	ps_expect json '.draft' contains '"preset: redis"'
	ps_expect json '.draft' contains '"DATABASE_URL: ${postgres.url}"'
	ps_expect json '.draft' contains '"CACHE_URL: ${redis.url}"'
	ps_expect json '.draft' contains '"PORT: ${port}"'
}

# step: SC-2.2 Write the draft into a copy and show the compose file Envstack writes from it
# plan: {"id":"SC-2.2","kind":"cli","name":"Write the draft into a copy and show the compose file Envstack writes from it","cli":{"command":"bash","args":["-c","set -o pipefail; d=$(mktemp -d) && cp -r examples/envstack-init/repos/notes/. \"$d\" && envstack init --dir \"$d\" > /dev/null && grep -c '^compose:' \"$d/envstack.yaml\"; envstack compose show --file \"$d/envstack.yaml\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"0\n"},{"subject":"stdout","op":"contains","value":"image: postgres:16-alpine"},{"subject":"stdout","op":"contains","value":"pg_isready"},{"subject":"stdout","op":"contains","value":"image: redis:7-alpine"},{"subject":"stdout","op":"contains","value":"redis-cli"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; d=$(mktemp -d) && cp -r examples/envstack-init/repos/notes/. "$d" && envstack init --dir "$d" > /dev/null && grep -c '\''^compose:'\'' "$d/envstack.yaml"; envstack compose show --file "$d/envstack.yaml"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"0\n"'
	ps_expect stdout '' contains '"image: postgres:16-alpine"'
	ps_expect stdout '' contains '"pg_isready"'
	ps_expect stdout '' contains '"image: redis:7-alpine"'
	ps_expect stdout '' contains '"redis-cli"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

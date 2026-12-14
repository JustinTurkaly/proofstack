#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Stores that can't be reached or don't exist
# plan: {"id":"SC-4","title":"Stores that can't be reached or don't exist","covers":["REQ-9"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Read a stopped store
# plan: {"id":"SC-4.1","kind":"cli","name":"Read a stopped store","cli":{"command":"sh","args":["-c","docker compose -p stores-main stop cache >/dev/null 2>&1; envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml; c=$?; docker compose -p stores-main start cache >/dev/null 2>&1; exit $c"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.error.message","op":"contains","value":"store cache can't be reached"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack health"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p stores-main stop cache >/dev/null 2>&1; envstack data schema cache --json --file examples/envstack-stores/stack/envstack.yaml; c=$?; docker compose -p stores-main start cache >/dev/null 2>&1; exit $c'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.error.message' contains '"store cache can'\''t be reached"'
	ps_expect json '.error.fix' contains '"envstack health"'
}

# step: SC-4.2 Read a missing table
# plan: {"id":"SC-4.2","kind":"cli","name":"Read a missing table","cli":{"command":"envstack","args":["data","schema","db.ads.nope","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"no store named db.ads.nope"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack data stores"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'schema' \
		--arg 'db.ads.nope' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' contains '"no store named db.ads.nope"'
	ps_expect json '.error.fix' contains '"envstack data stores"'
}

# step: SC-4.3 Take the stack down
# plan: {"id":"SC-4.3","kind":"cli","name":"Take the stack down","cli":{"command":"envstack","args":["down","--json","--file","examples/envstack-stores/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'down' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-stores/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 init drafts a stack file from a compose file
# plan: {"id":"SC-1","title":"init drafts a stack file from a compose file","covers":["REQ-1","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Draft the shop repo as JSON without writing
# plan: {"id":"SC-1.1","kind":"cli","name":"Draft the shop repo as JSON without writing","cli":{"command":"envstack","args":["init","--dry-run","--json","--dir","examples/envstack-init/repos/shop"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.name","op":"equals","value":"shop"},{"subject":"json","path":"$.dry_run","op":"equals","value":true},{"subject":"json","path":"$.new_compose","op":"equals","value":false},{"subject":"json","path":"$.draft","op":"contains","value":"go: ./cmd/api"},{"subject":"json","path":"$.draft","op":"contains","value":"DATABASE_URL: ${db.url}/shop?sslmode=disable"},{"subject":"json","path":"$.draft","op":"contains","value":"REDIS_URL: ${cache.url}"},{"subject":"json","path":"$.draft","op":"contains","value":"LOG_LEVEL: ${env.LOG_LEVEL:-info}"},{"subject":"json","path":"$.draft","op":"contains","value":"wait: completed"},{"subject":"json","path":"$.draft","op":"contains","value":"pass: { env: CONFIG_FILE }"},{"subject":"json","path":"$.draft","op":"contains","value":"db.url: postgres://shop:shop@${host}:${db.port.5432}/shop?sslmode=disable"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'init' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--dir' \
		--arg 'examples/envstack-init/repos/shop'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.name' equals '"shop"'
	ps_expect json '.dry_run' equals 'true'
	ps_expect json '.new_compose' equals 'false'
	ps_expect json '.draft' contains '"go: ./cmd/api"'
	ps_expect json '.draft' contains '"DATABASE_URL: ${db.url}/shop?sslmode=disable"'
	ps_expect json '.draft' contains '"REDIS_URL: ${cache.url}"'
	ps_expect json '.draft' contains '"LOG_LEVEL: ${env.LOG_LEVEL:-info}"'
	ps_expect json '.draft' contains '"wait: completed"'
	ps_expect json '.draft' contains '"pass: { env: CONFIG_FILE }"'
	ps_expect json '.draft' contains '"db.url: postgres://shop:shop@${host}:${db.port.5432}/shop?sslmode=disable"'
}

# step: SC-1.2 List what the draft couldn't settle
# plan: {"id":"SC-1.2","kind":"cli","name":"List what the draft couldn't settle","cli":{"command":"bash","args":["-c","set -o pipefail; envstack init --dry-run --json --dir examples/envstack-init/repos/shop | jq -r '.couldnt[].what'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"cache has no healthcheck"},{"subject":"stdout","op":"contains","value":"cmd/seed doesn't seem to listen"},{"subject":"stdout","op":"contains","value":"search.addr to localhost:9200"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; envstack init --dry-run --json --dir examples/envstack-init/repos/shop | jq -r '\''.couldnt[].what'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"cache has no healthcheck"'
	ps_expect stdout '' contains '"cmd/seed doesn'\''t seem to listen"'
	ps_expect stdout '' contains '"search.addr to localhost:9200"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

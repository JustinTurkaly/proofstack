#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 A dry run prints the resolved plan
# plan: {"id":"SC-1","title":"A dry run prints the resolved plan","covers":["REQ-4","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Plan the example stack as JSON
# plan: {"id":"SC-1.1","kind":"cli","name":"Plan the example stack as JSON","cli":{"command":"envstack","args":["up","--dry-run","--json","--file","envstack/stackfile/testdata/layered/envstack.yaml","--instance","proof"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.dry_run","op":"equals","value":true},{"subject":"json","path":"$.project","op":"equals","value":"demo-proof"},{"subject":"json","path":"$.services[3].name","op":"equals","value":"web"},{"subject":"json","path":"$.services[3].step","op":"equals","value":2},{"subject":"json","path":"$.services[3].env.CONSOLE_URL","op":"equals","value":"http://127.0.0.1:8081"},{"subject":"json","path":"$.services[0].env.DATABASE_URL","op":"equals","value":"postgres://postgres:••••@127.0.0.1:5432/console?sslmode=disable"},{"subject":"json","path":"$.services[0].env.SEED_ADMIN_TOKEN","op":"equals","value":"••••"},{"subject":"stdout","op":"contains","value":":demo@","not":true},{"subject":"stdout","op":"contains","value":"dev-token","not":true}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--dry-run' \
		--arg '--json' \
		--arg '--file' \
		--arg 'envstack/stackfile/testdata/layered/envstack.yaml' \
		--arg '--instance' \
		--arg 'proof'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.dry_run' equals 'true'
	ps_expect json '.project' equals '"demo-proof"'
	ps_expect json '.services[3].name' equals '"web"'
	ps_expect json '.services[3].step' equals '2'
	ps_expect json '.services[3].env.CONSOLE_URL' equals '"http://127.0.0.1:8081"'
	ps_expect json '.services[0].env.DATABASE_URL' equals '"postgres://postgres:••••@127.0.0.1:5432/console?sslmode=disable"'
	ps_expect json '.services[0].env.SEED_ADMIN_TOKEN' equals '"••••"'
	ps_expect --not stdout '' contains '":demo@"'
	ps_expect --not stdout '' contains '"dev-token"'
}

# step: SC-1.2 Hash the compose file around a dry run
# plan: {"id":"SC-1.2","kind":"cli","name":"Hash the compose file around a dry run","cli":{"command":"bash","args":["-c","set -e; f=envstack/stackfile/testdata/layered/compose.yaml; a=$(sha256sum \"$f\"); envstack up --dry-run --file envstack/stackfile/testdata/layered/envstack.yaml >/dev/null 2>&1; b=$(sha256sum \"$f\"); test \"$a\" = \"$b\" && echo unchanged"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"unchanged\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -e; f=envstack/stackfile/testdata/layered/compose.yaml; a=$(sha256sum "$f"); envstack up --dry-run --file envstack/stackfile/testdata/layered/envstack.yaml >/dev/null 2>&1; b=$(sha256sum "$f"); test "$a" = "$b" && echo unchanged'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"unchanged\n"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

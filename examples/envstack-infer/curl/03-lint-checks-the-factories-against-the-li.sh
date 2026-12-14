#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 Lint checks the factories against the live schemas
# plan: {"id":"SC-3","title":"Lint checks the factories against the live schemas","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Lint the drafts
# plan: {"id":"SC-3.1","kind":"cli","name":"Lint the drafts","cli":{"command":"envstack","args":["data","lint","--json","--file","examples/envstack-infer/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.problems","op":"count","value":0},{"subject":"json","path":"$.checked","op":"count","value":7},{"subject":"json","path":"$.skipped[0].store","op":"equals","value":"create_campaign"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'lint' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-infer/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.problems' count '0'
	ps_expect json '.checked' count '7'
	ps_expect json '.skipped[0].store' equals '"create_campaign"'
}

# step: SC-3.2 Lint after a rename
# plan: {"id":"SC-3.2","kind":"cli","name":"Lint after a rename","cli":{"command":"sh","args":["-c","docker compose -p infer-main exec -T db psql -U console -At -c 'ALTER TABLE advertisers RENAME COLUMN name TO display_name' >/dev/null && envstack data lint --json --file examples/envstack-infer/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems","op":"count","value":2},{"subject":"json","path":"$.error.problems[0].path","op":"equals","value":"$.advertiser.fields.name"},{"subject":"json","path":"$.error.problems[0].fix","op":"contains","value":"now called display_name"},{"subject":"json","path":"$.error.problems[1].message","op":"contains","value":"display_name of db.console.advertisers needs a value"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p infer-main exec -T db psql -U console -At -c '\''ALTER TABLE advertisers RENAME COLUMN name TO display_name'\'' >/dev/null && envstack data lint --json --file examples/envstack-infer/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems' count '2'
	ps_expect json '.error.problems[0].path' equals '"$.advertiser.fields.name"'
	ps_expect json '.error.problems[0].fix' contains '"now called display_name"'
	ps_expect json '.error.problems[1].message' contains '"display_name of db.console.advertisers needs a value"'
}

# step: SC-3.3 Lint after undoing it
# plan: {"id":"SC-3.3","kind":"cli","name":"Lint after undoing it","cli":{"command":"sh","args":["-c","docker compose -p infer-main exec -T db psql -U console -At -c 'ALTER TABLE advertisers RENAME COLUMN display_name TO name' >/dev/null && envstack data lint --json --file examples/envstack-infer/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.problems","op":"count","value":0}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'docker compose -p infer-main exec -T db psql -U console -At -c '\''ALTER TABLE advertisers RENAME COLUMN display_name TO name'\'' >/dev/null && envstack data lint --json --file examples/envstack-infer/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.problems' count '0'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The sample plugin passes conformance
# plan: {"id":"SC-1","title":"The sample plugin passes conformance","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Build the sample plugin and run conformance against it
# plan: {"id":"SC-1.1","kind":"cli","name":"Build the sample plugin and run conformance against it","covers":["REQ-2","REQ-3"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/store-plugins && mkdir -p /tmp/store-plugins/bin && go build -o /tmp/store-plugins/bin/envstack-store-jsonfile ./examples/store-plugins/envstack-store-jsonfile && PATH=/tmp/store-plugins/bin:$PATH envstack conformance store jsonfile --url jsonfile:///tmp/store-plugins/data --path customers --json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.passed","op":"equals","value":true},{"subject":"json","path":"$.plugin","op":"equals","value":"envstack-store-jsonfile"},{"subject":"json","path":"$.cases[0].id","op":"equals","value":"SP-1"},{"subject":"json","path":"$.cases[3].status","op":"equals","value":"passed"},{"subject":"json","path":"$.cases[6].status","op":"equals","value":"passed"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/store-plugins && mkdir -p /tmp/store-plugins/bin && go build -o /tmp/store-plugins/bin/envstack-store-jsonfile ./examples/store-plugins/envstack-store-jsonfile && PATH=/tmp/store-plugins/bin:$PATH envstack conformance store jsonfile --url jsonfile:///tmp/store-plugins/data --path customers --json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.passed' equals 'true'
	ps_expect json '.plugin' equals '"envstack-store-jsonfile"'
	ps_expect json '.cases[0].id' equals '"SP-1"'
	ps_expect json '.cases[3].status' equals '"passed"'
	ps_expect json '.cases[6].status' equals '"passed"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

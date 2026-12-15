#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Run Hurl from its container image
# plan: {"id":"SC-2","title":"Run Hurl from its container image","covers":["REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the demo suite with fetching left out
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the demo suite with fetching left out","cli":{"command":"sh","args":["-c","rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=path,fetch proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/container.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.summary.passed","op":"equals","value":3}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=path,fetch proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/container.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.summary.passed' equals '3'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1

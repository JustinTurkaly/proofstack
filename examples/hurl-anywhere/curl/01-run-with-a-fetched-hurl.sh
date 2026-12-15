#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Run with a fetched Hurl
# plan: {"id":"SC-1","title":"Run with a fetched Hurl","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the demo suite with an empty cache and no local Hurl
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the demo suite with an empty cache and no local Hurl","cli":{"command":"sh","args":["-c","rm -rf /tmp/h181 && rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=path,container proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/fetch.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.summary.passed","op":"equals","value":3}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/h181 && rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=path,container proofstack --json run /tmp/h181/run && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/fetch.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.summary.passed' equals '3'
}

# step: SC-1.2 Read the checked mark on the cached Hurl
# plan: {"id":"SC-1.2","kind":"cli","name":"Read the checked mark on the cached Hurl","cli":{"command":"cat","args":["/tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/.ok"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"{{linux_amd64_sha256}}"}]}
step_2() {
	ps_cli 'cat' \
		--arg '/tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/.ok'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"{{linux_amd64_sha256}}"'
}

# step: SC-1.3 Ask the cached Hurl its version
# plan: {"id":"SC-1.3","kind":"cli","name":"Ask the cached Hurl its version","cli":{"command":"/tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/bin/hurl","args":["--version"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"starts_with","value":"hurl {{pinned}} "}]}
step_3() {
	ps_cli '/tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/bin/hurl' \
		--arg '--version'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' starts_with '"hurl {{pinned}} "'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Say what was tried when nothing works
# plan: {"id":"SC-5","title":"Say what was tried when nothing works","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Run the demo suite with every way left out
# plan: {"id":"SC-5.1","kind":"cli","name":"Run the demo suite with every way left out","cli":{"command":"sh","args":["-c","rm -rf /tmp/h181/run && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_HURL_SKIP=path,fetch,container proofstack --json run /tmp/h181/run"]},"expect":[{"subject":"exit_code","op":"equals","value":3},{"subject":"json","path":"$.error.message","op":"contains","value":"path: left out by PROOFSTACK_HURL_SKIP"},{"subject":"json","path":"$.error.message","op":"contains","value":"fetch: left out"},{"subject":"json","path":"$.error.message","op":"contains","value":"container: left out"},{"subject":"json","path":"$.error.fix","op":"contains","value":"install Hurl {{pinned}}"},{"subject":"json","path":"$.error.fix","op":"contains","value":"start Docker"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/h181/run && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PROOFSTACK_HURL_SKIP=path,fetch,container proofstack --json run /tmp/h181/run'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '3'
	ps_expect json '.error.message' contains '"path: left out by PROOFSTACK_HURL_SKIP"'
	ps_expect json '.error.message' contains '"fetch: left out"'
	ps_expect json '.error.message' contains '"container: left out"'
	ps_expect json '.error.fix' contains '"install Hurl {{pinned}}"'
	ps_expect json '.error.fix' contains '"start Docker"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Warn about another local version
# plan: {"id":"SC-4","title":"Warn about another local version","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run the demo suite with a local Hurl that says 7.1.0
# plan: {"id":"SC-4.1","kind":"cli","name":"Run the demo suite with a local Hurl that says 7.1.0","cli":{"command":"sh","args":["-c","mkdir -p /tmp/h181/old && printf '#!/bin/sh\\nif [ \"$1\" = --version ]; then echo \"hurl 7.1.0 (old)\"; exit 0; fi\\nexec /tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/bin/hurl \"$@\"\\n' > /tmp/h181/old/hurl && chmod +x /tmp/h181/old/hurl && rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PATH=/tmp/h181/old:$PATH PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=fetch,container proofstack --json run /tmp/h181/run 2>&1 && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/old.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"warning: Hurl on PATH is 7.1.0, and Proofstack and CI use {{pinned}}"},{"subject":"stdout","op":"contains","value":"\"status\": \"passed\""}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'mkdir -p /tmp/h181/old && printf '\''#!/bin/sh\nif [ "$1" = --version ]; then echo "hurl 7.1.0 (old)"; exit 0; fi\nexec /tmp/h181/cache/tools/hurl/8.0.1/linux-amd64-cac7c4670d69/bin/hurl "$@"\n'\'' > /tmp/h181/old/hurl && chmod +x /tmp/h181/old/hurl && rm -rf /tmp/h181/run && mkdir -p /tmp/h181/ir && cp -r examples/hurl-anywhere/demo/hurl /tmp/h181/run && PATH=/tmp/h181/old:$PATH PROOFSTACK_CACHE_DIR=/tmp/h181/cache PROOFSTACK_HURL_SKIP=fetch,container proofstack --json run /tmp/h181/run 2>&1 && cp /tmp/h181/run/.proofstack/run.json /tmp/h181/ir/old.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"warning: Hurl on PATH is 7.1.0, and Proofstack and CI use {{pinned}}"'
	ps_expect stdout '' contains '"\"status\": \"passed\""'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

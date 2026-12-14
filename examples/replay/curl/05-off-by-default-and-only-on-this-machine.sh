#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Off by default, and only on this machine
# plan: {"id":"SC-5","title":"Off by default, and only on this machine","covers":["REQ-6","REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Ask to record a service on another machine
# plan: {"id":"SC-5.1","kind":"cli","name":"Ask to record a service on another machine","cli":{"command":"proofstack","args":["--json","run","--replay","demo=10.0.0.5:2345","/tmp/replay-demo"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"contains","value":"loopback"}]}
step_1() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'run' \
		--arg '--replay' \
		--arg 'demo=10.0.0.5:2345' \
		--arg '/tmp/replay-demo'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.code' equals '2'
	ps_expect json '.error.message' contains '"loopback"'
}

# step: SC-5.2 Run the demo plan without replay
# plan: {"id":"SC-5.2","kind":"cli","name":"Run the demo plan without replay","cli":{"command":"sh","args":["-c","rm -rf /tmp/replay-plain && cp -r examples/replay/demo/curl /tmp/replay-plain && proofstack --json run /tmp/replay-plain > /tmp/replay-plain.json && jq -c '{status, replays: has(\"replays\"), dir: $dir}' --arg dir \"$(test -e /tmp/replay-plain/.proofstack/replay && echo yes || echo no)\" /tmp/replay-plain.json"],"env":[{"name":"PROOFSTACK_VAR_api_token","value":"{{demo_token}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.replays","op":"equals","value":false},{"subject":"json","path":"$.dir","op":"equals","value":"no"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/replay-plain && cp -r examples/replay/demo/curl /tmp/replay-plain && proofstack --json run /tmp/replay-plain > /tmp/replay-plain.json && jq -c '\''{status, replays: has("replays"), dir: $dir}'\'' --arg dir "$(test -e /tmp/replay-plain/.proofstack/replay && echo yes || echo no)" /tmp/replay-plain.json' \
		--env 'PROOFSTACK_VAR_api_token={{demo_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.replays' equals 'false'
	ps_expect json '.dir' equals '"no"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1

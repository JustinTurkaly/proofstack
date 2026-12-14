#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Record a run with replay
# plan: {"id":"SC-1","title":"Record a run with replay","covers":["REQ-1","REQ-2","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the demo plan with replay on
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the demo plan with replay on","cli":{"command":"sh","args":["-c","rm -rf /tmp/replay-demo && cp -r examples/replay/demo/curl /tmp/replay-demo && proofstack --json run --replay demo={{dlv_addr}} --replay-module github.com/JustinTurkaly/proofstack --commit \"$(git rev-parse HEAD)\" --html /tmp/replay-demo/evidence.html /tmp/replay-demo"],"env":[{"name":"PROOFSTACK_VAR_api_token","value":"{{demo_token}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.replays[0]","op":"ends_with","value":"/.proofstack/replay/demo.json"},{"subject":"duration","op":"less_than","value":60000}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/replay-demo && cp -r examples/replay/demo/curl /tmp/replay-demo && proofstack --json run --replay demo={{dlv_addr}} --replay-module github.com/JustinTurkaly/proofstack --commit "$(git rev-parse HEAD)" --html /tmp/replay-demo/evidence.html /tmp/replay-demo' \
		--env 'PROOFSTACK_VAR_api_token={{demo_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.replays[0]' ends_with '"/.proofstack/replay/demo.json"'
	ps_expect duration '' less_than '60000'
}

# step: SC-1.2 Validate the run and the replay
# plan: {"id":"SC-1.2","kind":"cli","name":"Validate the run and the replay","cli":{"command":"proofstack","args":["--json","validate","/tmp/replay-demo/.proofstack/run.json","/tmp/replay-demo/.proofstack/replay/demo.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'proofstack' \
		--arg '--json' \
		--arg 'validate' \
		--arg '/tmp/replay-demo/.proofstack/run.json' \
		--arg '/tmp/replay-demo/.proofstack/replay/demo.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-1.3 Count the steps linked to a recording
# plan: {"id":"SC-1.3","kind":"cli","name":"Count the steps linked to a recording","cli":{"command":"sh","args":["-c","jq -c '{linked: [.scenarios[].steps[] | select(.replay)] | length, health: ([.scenarios[].steps[] | select(.id == \"SC-1.4\") | has(\"replay\")] | .[0]), order_stops: ([.scenarios[].steps[] | select(.id == \"SC-1.1\") | .replay.stops] | .[0])}' /tmp/replay-demo/.proofstack/run.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.linked","op":"equals","value":4},{"subject":"json","path":"$.health","op":"equals","value":false},{"subject":"json","path":"$.order_stops","op":"greater_than","value":10}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -c '\''{linked: [.scenarios[].steps[] | select(.replay)] | length, health: ([.scenarios[].steps[] | select(.id == "SC-1.4") | has("replay")] | .[0]), order_stops: ([.scenarios[].steps[] | select(.id == "SC-1.1") | .replay.stops] | .[0])}'\'' /tmp/replay-demo/.proofstack/run.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.linked' equals '4'
	ps_expect json '.health' equals 'false'
	ps_expect json '.order_stops' greater_than '10'
}

# step: SC-1.4 Ask the service for its health after recording
# plan: {"id":"SC-1.4","kind":"cli","name":"Ask the service for its health after recording","cli":{"command":"curl","args":["-sf","{{demo_url}}/healthz"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"ok"}]}
step_4() {
	ps_cli 'curl' \
		--arg '-sf' \
		--arg '{{demo_url}}/healthz'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"ok"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1

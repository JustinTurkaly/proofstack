#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 An environment that isn't healthy stops the run before its first step
# plan: {"id":"SC-5","title":"An environment that isn't healthy stops the run before its first step","covers":["REQ-5","REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Run a plan whose prices mock is missing
# plan: {"id":"SC-5.1","kind":"cli","name":"Run a plan whose prices mock is missing","covers":["REQ-5","REQ-6"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-ensure-bad /tmp/envstack-ensure-ran && cp -r examples/envstack-ensure/fixtures/unhealthy /tmp/envstack-ensure-bad && proofstack --json run --stack examples/envstack-ensure/stack/broken.yaml --instance broken /tmp/envstack-ensure-bad; code=$?; test -e /tmp/envstack-ensure-ran || echo no step ran >&2; exit $code"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.status","op":"equals","value":"not_run"},{"subject":"json","path":"$.unhealthy[0]","op":"equals","value":"prices (failed)"},{"subject":"json","path":"$.error.message","op":"contains","value":"isn't healthy"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack health --instance broken"},{"subject":"json","path":"$.report.healthy","op":"equals","value":false},{"subject":"stderr","op":"contains","value":"no step ran"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-ensure-bad /tmp/envstack-ensure-ran && cp -r examples/envstack-ensure/fixtures/unhealthy /tmp/envstack-ensure-bad && proofstack --json run --stack examples/envstack-ensure/stack/broken.yaml --instance broken /tmp/envstack-ensure-bad; code=$?; test -e /tmp/envstack-ensure-ran || echo no step ran >&2; exit $code'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.status' equals '"not_run"'
	ps_expect json '.unhealthy[0]' equals '"prices (failed)"'
	ps_expect json '.error.message' contains '"isn'\''t healthy"'
	ps_expect json '.error.fix' contains '"envstack health --instance broken"'
	ps_expect json '.report.healthy' equals 'false'
	ps_expect stderr '' contains '"no step ran"'
}

# step: SC-5.2 Take the broken instance down
# plan: {"id":"SC-5.2","kind":"cli","name":"Take the broken instance down","covers":["REQ-5","REQ-6"],"cli":{"command":"sh","args":["-c","envstack down --file examples/envstack-ensure/stack/broken.yaml --instance broken"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-ensure/stack/broken.yaml --instance broken'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

# step: SC-5.3 Run three scenarios that need two environments
# plan: {"id":"SC-5.3","kind":"cli","name":"Run three scenarios that need two environments","covers":["REQ-5","REQ-6"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-ensure-groups && cp -r examples/envstack-ensure/fixtures/groups /tmp/envstack-ensure-groups && proofstack --json run --stack examples/envstack-ensure/stack/envstack.yaml /tmp/envstack-ensure-groups && jq -r '[.scenarios[].id] | join(\" \")' /tmp/envstack-ensure-groups/.proofstack/run.json >&2"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.environment","op":"count","value":2},{"subject":"json","path":"$.environment[0].scenarios","op":"count","value":2},{"subject":"json","path":"$.environment[0].scenarios[1]","op":"equals","value":"G-3"},{"subject":"json","path":"$.environment[1].scenarios[0]","op":"equals","value":"G-2"},{"subject":"json","path":"$.environment[1].data","op":"equals","value":"loaded"},{"subject":"stderr","op":"contains","value":"G-1 G-2 G-3"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-ensure-groups && cp -r examples/envstack-ensure/fixtures/groups /tmp/envstack-ensure-groups && proofstack --json run --stack examples/envstack-ensure/stack/envstack.yaml /tmp/envstack-ensure-groups && jq -r '\''[.scenarios[].id] | join(" ")'\'' /tmp/envstack-ensure-groups/.proofstack/run.json >&2'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.environment' count '2'
	ps_expect json '.environment[0].scenarios' count '2'
	ps_expect json '.environment[0].scenarios[1]' equals '"G-3"'
	ps_expect json '.environment[1].scenarios[0]' equals '"G-2"'
	ps_expect json '.environment[1].data' equals '"loaded"'
	ps_expect stderr '' contains '"G-1 G-2 G-3"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1
ps_run step_2 'SC-5.2' 0 0 || exit 1
ps_run step_3 'SC-5.3' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Factories are read from YAML and checked
# plan: {"id":"SC-1","title":"Factories are read from YAML and checked","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the ads stack
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the ads stack","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-factories/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies","op":"count","value":2},{"subject":"json","path":"$.services","op":"count","value":1}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-factories/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies' count '2'
	ps_expect json '.services' count '1'
}

# step: SC-1.2 List the factories
# plan: {"id":"SC-1.2","kind":"cli","name":"List the factories","cli":{"command":"envstack","args":["data","factories","--json","--file","examples/envstack-factories/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.factories","op":"count","value":3},{"subject":"json","path":"$.factories[0].name","op":"equals","value":"advertiser"},{"subject":"json","path":"$.factories[1].store","op":"equals","value":"db.console.campaigns"},{"subject":"json","path":"$.factories[1].traits","op":"count","value":3},{"subject":"json","path":"$.factories[2].via","op":"equals","value":"api"}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'factories' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-factories/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.factories' count '3'
	ps_expect json '.factories[0].name' equals '"advertiser"'
	ps_expect json '.factories[1].store' equals '"db.console.campaigns"'
	ps_expect json '.factories[1].traits' count '3'
	ps_expect json '.factories[2].via' equals '"api"'
}

# step: SC-1.3 Check a broken factories file
# plan: {"id":"SC-1.3","kind":"cli","name":"Check a broken factories file","cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-bad-factories && mkdir -p /tmp/envstack-bad-factories/envstack/factories && printf '%s\\n' 'user:' '  store: db.app.users' '  fields:' '    name: { fake: wizard }' '    team: { ref: team }' '  tratis: {}' > /tmp/envstack-bad-factories/envstack/factories/users.yaml && envstack data factories --json --file /tmp/envstack-bad-factories/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems","op":"count","value":1},{"subject":"json","path":"$.error.problems[0].path","op":"equals","value":"$.user.tratis"},{"subject":"json","path":"$.error.problems[0].fix","op":"contains","value":"traits"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack schema factory"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-bad-factories && mkdir -p /tmp/envstack-bad-factories/envstack/factories && printf '\''%s\n'\'' '\''user:'\'' '\''  store: db.app.users'\'' '\''  fields:'\'' '\''    name: { fake: wizard }'\'' '\''    team: { ref: team }'\'' '\''  tratis: {}'\'' > /tmp/envstack-bad-factories/envstack/factories/users.yaml && envstack data factories --json --file /tmp/envstack-bad-factories/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems' count '1'
	ps_expect json '.error.problems[0].path' equals '"$.user.tratis"'
	ps_expect json '.error.problems[0].fix' contains '"traits"'
	ps_expect json '.error.fix' contains '"envstack schema factory"'
}

# step: SC-1.4 Check generators and refs
# plan: {"id":"SC-1.4","kind":"cli","name":"Check generators and refs","cli":{"command":"sh","args":["-c","sed -i '/tratis/d' /tmp/envstack-bad-factories/envstack/factories/users.yaml && envstack data factories --json --file /tmp/envstack-bad-factories/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems","op":"count","value":2},{"subject":"json","path":"$.error.problems[0].message","op":"contains","value":"isn't a kind envstack makes"},{"subject":"json","path":"$.error.problems[1].message","op":"contains","value":"ref names no factory team"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'sed -i '\''/tratis/d'\'' /tmp/envstack-bad-factories/envstack/factories/users.yaml && envstack data factories --json --file /tmp/envstack-bad-factories/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems' count '2'
	ps_expect json '.error.problems[0].message' contains '"isn'\''t a kind envstack makes"'
	ps_expect json '.error.problems[1].message' contains '"ref names no factory team"'
}

# step: SC-1.5 Print the factory schema
# plan: {"id":"SC-1.5","kind":"cli","name":"Print the factory schema","cli":{"command":"envstack","args":["schema","factory"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.title","op":"equals","value":"Envstack factories file"},{"subject":"stdout","op":"contains","value":"\"via\": { \"enum\": [\"api\"]"}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'factory'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.title' equals '"Envstack factories file"'
	ps_expect stdout '' contains '"\"via\": { \"enum\": [\"api\"]"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1
ps_run step_5 'SC-1.5' 0 0 || exit 1

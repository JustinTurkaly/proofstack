#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Datasets are read from YAML and checked
# plan: {"id":"SC-1","title":"Datasets are read from YAML and checked","covers":["REQ-1","REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Start the shop stack
# plan: {"id":"SC-1.1","kind":"cli","name":"Start the shop stack","cli":{"command":"envstack","args":["up","--json","--file","examples/envstack-datasets/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.healthy","op":"equals","value":true},{"subject":"json","path":"$.dependencies","op":"count","value":3},{"subject":"json","path":"$.dataset","op":"equals","value":"demo"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-datasets/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.healthy' equals 'true'
	ps_expect json '.dependencies' count '3'
	ps_expect json '.dataset' equals '"demo"'
}

# step: SC-1.2 List the datasets
# plan: {"id":"SC-1.2","kind":"cli","name":"List the datasets","cli":{"command":"envstack","args":["data","datasets","--json","--file","examples/envstack-datasets/stack/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.datasets","op":"count","value":2},{"subject":"json","path":"$.datasets[1].name","op":"equals","value":"demo"},{"subject":"json","path":"$.datasets[1].include[0]","op":"equals","value":"customers"},{"subject":"json","path":"$.datasets[1].records","op":"count","value":3},{"subject":"json","path":"$.datasets[1].outputs","op":"count","value":2}]}
step_2() {
	ps_cli 'envstack' \
		--arg 'data' \
		--arg 'datasets' \
		--arg '--json' \
		--arg '--file' \
		--arg 'examples/envstack-datasets/stack/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.datasets' count '2'
	ps_expect json '.datasets[1].name' equals '"demo"'
	ps_expect json '.datasets[1].include[0]' equals '"customers"'
	ps_expect json '.datasets[1].records' count '3'
	ps_expect json '.datasets[1].outputs' count '2'
}

# step: SC-1.3 Check a broken datasets file
# plan: {"id":"SC-1.3","kind":"cli","name":"Check a broken datasets file","cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-bad-datasets && mkdir -p /tmp/envstack-bad-datasets && cp -r examples/envstack-datasets/stack/envstack examples/envstack-datasets/stack/envstack.yaml /tmp/envstack-bad-datasets/ && printf '%s\\n' 'again:' '  include: [customers, missing]' '  make:' '    bad: \"customer:gold\"' > /tmp/envstack-bad-datasets/envstack/datasets/again.yaml && envstack data datasets --json --file /tmp/envstack-bad-datasets/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems","op":"count","value":2},{"subject":"json","path":"$.error.problems[0].message","op":"contains","value":"no trait gold"},{"subject":"json","path":"$.error.problems[1].message","op":"contains","value":"no dataset missing"},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack schema dataset"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-bad-datasets && mkdir -p /tmp/envstack-bad-datasets && cp -r examples/envstack-datasets/stack/envstack examples/envstack-datasets/stack/envstack.yaml /tmp/envstack-bad-datasets/ && printf '\''%s\n'\'' '\''again:'\'' '\''  include: [customers, missing]'\'' '\''  make:'\'' '\''    bad: "customer:gold"'\'' > /tmp/envstack-bad-datasets/envstack/datasets/again.yaml && envstack data datasets --json --file /tmp/envstack-bad-datasets/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems' count '2'
	ps_expect json '.error.problems[0].message' contains '"no trait gold"'
	ps_expect json '.error.problems[1].message' contains '"no dataset missing"'
	ps_expect json '.error.fix' contains '"envstack schema dataset"'
}

# step: SC-1.4 Two datasets make the same record
# plan: {"id":"SC-1.4","kind":"cli","name":"Two datasets make the same record","cli":{"command":"sh","args":["-c","printf '%s\\n' 'again:' '  include: [customers]' '  make:' '    ava: customer' > /tmp/envstack-bad-datasets/envstack/datasets/again.yaml && envstack data datasets --json --file /tmp/envstack-bad-datasets/envstack.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.problems","op":"count","value":1},{"subject":"json","path":"$.error.problems[0].message","op":"contains","value":"record ava is made by both customers and again"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'printf '\''%s\n'\'' '\''again:'\'' '\''  include: [customers]'\'' '\''  make:'\'' '\''    ava: customer'\'' > /tmp/envstack-bad-datasets/envstack/datasets/again.yaml && envstack data datasets --json --file /tmp/envstack-bad-datasets/envstack.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.problems' count '1'
	ps_expect json '.error.problems[0].message' contains '"record ava is made by both customers and again"'
}

# step: SC-1.5 Print the dataset schema
# plan: {"id":"SC-1.5","kind":"cli","name":"Print the dataset schema","cli":{"command":"envstack","args":["schema","dataset"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.title","op":"equals","value":"Envstack datasets file"}]}
step_5() {
	ps_cli 'envstack' \
		--arg 'schema' \
		--arg 'dataset'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.title' equals '"Envstack datasets file"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1
ps_run step_4 'SC-1.4' 0 0 || exit 1
ps_run step_5 'SC-1.5' 0 0 || exit 1

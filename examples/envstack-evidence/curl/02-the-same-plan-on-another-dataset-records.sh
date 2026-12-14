#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 The same plan on another dataset records a different dataset
# plan: {"id":"SC-2","title":"The same plan on another dataset records a different dataset","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Run the plan on dataset five
# plan: {"id":"SC-2.1","kind":"cli","name":"Run the plan on dataset five","covers":["REQ-2"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-evidence-five && cp -r examples/envstack-evidence/fixtures/five /tmp/envstack-evidence-five && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-five.json --html out/evidence-envstack-evidence-five.html /tmp/envstack-evidence-five >&2 && cat /tmp/envstack-evidence-five.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.environment[0].data.action","op":"equals","value":"loaded"},{"subject":"json","path":"$.environment[0].data.dataset","op":"equals","value":"five"},{"subject":"json","path":"$.environment[0].data.seed","op":"is_type","value":"number"},{"subject":"json","path":"$.environment[0].data.hash","op":"starts_with","value":"sha256:"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-evidence-five && cp -r examples/envstack-evidence/fixtures/five /tmp/envstack-evidence-five && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-five.json --html out/evidence-envstack-evidence-five.html /tmp/envstack-evidence-five >&2 && cat /tmp/envstack-evidence-five.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.environment[0].data.action' equals '"loaded"'
	ps_expect json '.environment[0].data.dataset' equals '"five"'
	ps_expect json '.environment[0].data.seed' is_type '"number"'
	ps_expect json '.environment[0].data.hash' starts_with '"sha256:"'
}

# step: SC-2.2 Compare the two runs' environments
# plan: {"id":"SC-2.2","kind":"cli","name":"Compare the two runs' environments","covers":["REQ-2"],"cli":{"command":"sh","args":["-c","jq -n --slurpfile a /tmp/envstack-evidence-two.json --slurpfile b /tmp/envstack-evidence-five.json '{datasets: [$a[0].environment[0].data.dataset, $b[0].environment[0].data.dataset], same_hash: ($a[0].environment[0].data.hash == $b[0].environment[0].data.hash), same_image: ($a[0].environment[0].parts == $b[0].environment[0].parts)}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.datasets[0]","op":"equals","value":"two"},{"subject":"json","path":"$.datasets[1]","op":"equals","value":"five"},{"subject":"json","path":"$.same_hash","op":"equals","value":true},{"subject":"json","path":"$.same_image","op":"equals","value":true}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -n --slurpfile a /tmp/envstack-evidence-two.json --slurpfile b /tmp/envstack-evidence-five.json '\''{datasets: [$a[0].environment[0].data.dataset, $b[0].environment[0].data.dataset], same_hash: ($a[0].environment[0].data.hash == $b[0].environment[0].data.hash), same_image: ($a[0].environment[0].parts == $b[0].environment[0].parts)}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.datasets[0]' equals '"two"'
	ps_expect json '.datasets[1]' equals '"five"'
	ps_expect json '.same_hash' equals 'true'
	ps_expect json '.same_image' equals 'true'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

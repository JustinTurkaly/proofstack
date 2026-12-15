#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The Run IR records what the scenarios ran against
# plan: {"id":"SC-1","title":"The Run IR records what the scenarios ran against","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the plan on dataset two
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the plan on dataset two","covers":["REQ-1"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-evidence-two && cp -r examples/envstack-evidence/fixtures/two /tmp/envstack-evidence-two && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-two.json --html out/evidence-envstack-evidence-two.html /tmp/envstack-evidence-two >&2 && jq '. + {part: (.environment[0].parts | map({(.name): .}) | add)}' /tmp/envstack-evidence-two.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.environment","op":"count","value":1},{"subject":"json","path":"$.environment[0].stack","op":"equals","value":"notes"},{"subject":"json","path":"$.environment[0].instance","op":"equals","value":"evidence"},{"subject":"json","path":"$.environment[0].source","op":"contains","value":"requires"},{"subject":"json","path":"$.environment[0].scenarios[0]","op":"equals","value":"E-1"},{"subject":"json","path":"$.part.db.mode","op":"exists"},{"subject":"json","path":"$.part.db.image","op":"contains","value":"postgres:16-alpine"},{"subject":"json","path":"$.part.db.image_id","op":"contains","value":"sha256:"},{"subject":"json","path":"$.part.prices.mode","op":"contains","value":"mock"},{"subject":"json","path":"$.environment[0].commit","op":"matches","value":"^[0-9a-f]{40}$"},{"subject":"json","path":"$.environment[0].healthy","op":"equals","value":true},{"subject":"json","path":"$.environment[0].health.healthy","op":"equals","value":true}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-evidence-two && cp -r examples/envstack-evidence/fixtures/two /tmp/envstack-evidence-two && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-two.json --html out/evidence-envstack-evidence-two.html /tmp/envstack-evidence-two >&2 && jq '\''. + {part: (.environment[0].parts | map({(.name): .}) | add)}'\'' /tmp/envstack-evidence-two.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.environment' count '1'
	ps_expect json '.environment[0].stack' equals '"notes"'
	ps_expect json '.environment[0].instance' equals '"evidence"'
	ps_expect json '.environment[0].source' contains '"requires"'
	ps_expect json '.environment[0].scenarios[0]' equals '"E-1"'
	ps_expect json '.part.db.mode' exists
	ps_expect json '.part.db.image' contains '"postgres:16-alpine"'
	ps_expect json '.part.db.image_id' contains '"sha256:"'
	ps_expect json '.part.prices.mode' contains '"mock"'
	ps_expect json '.environment[0].commit' matches '"^[0-9a-f]{40}$"'
	ps_expect json '.environment[0].healthy' equals 'true'
	ps_expect json '.environment[0].health.healthy' equals 'true'
}

# step: SC-1.2 The health report keeps no password
# plan: {"id":"SC-1.2","kind":"cli","name":"The health report keeps no password","covers":["REQ-1"],"cli":{"command":"sh","args":["-c","grep -c 'notes-pw-[2]12' /tmp/envstack-evidence-two.json; test $? -eq 1"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"0"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -c '\''notes-pw-[2]12'\'' /tmp/envstack-evidence-two.json; test $? -eq 1'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"0"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

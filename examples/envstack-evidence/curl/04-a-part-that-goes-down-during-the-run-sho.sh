#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A part that goes down during the run shows on the page
# plan: {"id":"SC-4","title":"A part that goes down during the run shows on the page","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run a plan that stops the database
# plan: {"id":"SC-4.1","kind":"cli","name":"Run a plan that stops the database","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/envstack-evidence-breaks && cp -r examples/envstack-evidence/fixtures/breaks /tmp/envstack-evidence-breaks && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-breaks.json --html out/evidence-envstack-evidence-breaks.html /tmp/envstack-evidence-breaks >&2 && jq '. + {change: (.environment[0].changes // [] | map({(.part): .}) | add)}' /tmp/envstack-evidence-breaks.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.environment[0].healthy","op":"equals","value":true},{"subject":"json","path":"$.change.db.from","op":"equals","value":"healthy"},{"subject":"json","path":"$.change.db.to","op":"equals","value":"failed"},{"subject":"json","path":"$.change.db.at","op":"exists"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/envstack-evidence-breaks && cp -r examples/envstack-evidence/fixtures/breaks /tmp/envstack-evidence-breaks && mkdir -p out && proofstack run --stack examples/envstack-ensure/stack/envstack.yaml --instance evidence -o /tmp/envstack-evidence-breaks.json --html out/evidence-envstack-evidence-breaks.html /tmp/envstack-evidence-breaks >&2 && jq '\''. + {change: (.environment[0].changes // [] | map({(.part): .}) | add)}'\'' /tmp/envstack-evidence-breaks.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.environment[0].healthy' equals 'true'
	ps_expect json '.change.db.from' equals '"healthy"'
	ps_expect json '.change.db.to' equals '"failed"'
	ps_expect json '.change.db.at' exists
}

# step: SC-4.2 Read the evidence page for the broken run
# plan: {"id":"SC-4.2","kind":"cli","name":"Read the evidence page for the broken run","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","grep -o 'db went from healthy to [a-z]* (seen [0-9:]* UTC)' out/evidence-envstack-evidence-breaks.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"matches","value":"db went from healthy to [a-z]+ \\(seen [0-9:]+ UTC\\)"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -o '\''db went from healthy to [a-z]* (seen [0-9:]* UTC)'\'' out/evidence-envstack-evidence-breaks.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' matches '"db went from healthy to [a-z]+ \\(seen [0-9:]+ UTC\\)"'
}

# step: SC-4.3 Take the evidence instance down
# plan: {"id":"SC-4.3","kind":"cli","name":"Take the evidence instance down","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","envstack down --file examples/envstack-ensure/stack/envstack.yaml --instance evidence"]},"expect":[{"subject":"exit_code","op":"equals","value":0}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'envstack down --file examples/envstack-ensure/stack/envstack.yaml --instance evidence'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1

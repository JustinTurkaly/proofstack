#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 The default page stays as it was
# plan: {"id":"SC-1","title":"The default page stays as it was","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Render with no style set and with the default named
# plan: {"id":"SC-1.1","kind":"cli","name":"Render with no style set and with the default named","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack plan -o a.html tests && proofstack plan --style default -o b.html tests && cmp a.html b.html && if grep -q proofstack-style a.html; then echo overlay; else echo plain; fi"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"plain"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack plan -o a.html tests && proofstack plan --style default -o b.html tests && cmp a.html b.html && if grep -q proofstack-style a.html; then echo overlay; else echo plain; fi'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"plain"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1

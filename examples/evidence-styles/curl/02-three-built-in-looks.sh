#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Three built-in looks
# plan: {"id":"SC-2","title":"Three built-in looks","covers":["REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 List the styles
# plan: {"id":"SC-2.1","kind":"cli","name":"List the styles","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack --json style list"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.styles[0].name","op":"equals","value":"default"},{"subject":"json","path":"$.styles[1].name","op":"equals","value":"compact"},{"subject":"json","path":"$.styles[2].name","op":"equals","value":"light"},{"subject":"json","path":"$.current.name","op":"equals","value":"default"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack --json style list'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.styles[0].name' equals '"default"'
	ps_expect json '.styles[1].name' equals '"compact"'
	ps_expect json '.styles[2].name' equals '"light"'
	ps_expect json '.current.name' equals '"default"'
}

# step: SC-2.2 Render the light and compact pages
# plan: {"id":"SC-2.2","kind":"cli","name":"Render the light and compact pages","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack plan --style light -o l.html tests && proofstack plan --style compact -o c.html tests && grep -o 'data-style=\"[a-z]*\"' l.html c.html && if cmp -s l.html c.html; then echo same; else echo different; fi"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"l.html:data-style=\"light\""},{"subject":"stdout","op":"contains","value":"c.html:data-style=\"compact\""},{"subject":"stdout","op":"contains","value":"different"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack plan --style light -o l.html tests && proofstack plan --style compact -o c.html tests && grep -o '\''data-style="[a-z]*"'\'' l.html c.html && if cmp -s l.html c.html; then echo same; else echo different; fi'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"l.html:data-style=\"light\""'
	ps_expect stdout '' contains '"c.html:data-style=\"compact\""'
	ps_expect stdout '' contains '"different"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

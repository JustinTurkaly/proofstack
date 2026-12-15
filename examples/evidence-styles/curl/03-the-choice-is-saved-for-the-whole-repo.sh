#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The choice is saved for the whole repo
# plan: {"id":"SC-3","title":"The choice is saved for the whole repo","covers":["REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Pick compact once, then render with no flag
# plan: {"id":"SC-3.1","kind":"cli","name":"Pick compact once, then render with no flag","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack --json style use compact >/dev/null && proofstack plan -o p.html tests && grep -o 'data-style=\"[a-z]*\"' p.html && cat proofstack.config.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"data-style=\"compact\""},{"subject":"stdout","op":"contains","value":"\"evidence_style\": \"compact\""}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack --json style use compact >/dev/null && proofstack plan -o p.html tests && grep -o '\''data-style="[a-z]*"'\'' p.html && cat proofstack.config.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"data-style=\"compact\""'
	ps_expect stdout '' contains '"\"evidence_style\": \"compact\""'
}

# step: SC-3.2 An org default applies only where the repo sets nothing
# plan: {"id":"SC-3.2","kind":"cli","name":"An org default applies only where the repo sets nothing","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && PROOFSTACK_STYLE=light proofstack plan -o a.html tests && proofstack style use compact >/dev/null && PROOFSTACK_STYLE=light proofstack plan -o b.html tests && grep -o 'data-style=\"[a-z]*\"' a.html b.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"a.html:data-style=\"light\""},{"subject":"stdout","op":"contains","value":"b.html:data-style=\"compact\""}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && PROOFSTACK_STYLE=light proofstack plan -o a.html tests && proofstack style use compact >/dev/null && PROOFSTACK_STYLE=light proofstack plan -o b.html tests && grep -o '\''data-style="[a-z]*"'\'' a.html b.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"a.html:data-style=\"light\""'
	ps_expect stdout '' contains '"b.html:data-style=\"compact\""'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

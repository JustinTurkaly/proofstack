#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-7 Bad or unsafe styles are refused plainly
# plan: {"id":"SC-7","title":"Bad or unsafe styles are refused plainly","covers":["REQ-8"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-7.1 A style name that doesn't exist
# plan: {"id":"SC-7.1","kind":"cli","name":"A style name that doesn't exist","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack --json plan --style neon -o p.html tests"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"there is no style called \"neon\""},{"subject":"stdout","op":"contains","value":"default, compact, light"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack --json plan --style neon -o p.html tests'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"there is no style called \"neon\""'
	ps_expect stdout '' contains '"default, compact, light"'
}

# step: SC-7.2 A style that loads a file from elsewhere
# plan: {"id":"SC-7.2","kind":"cli","name":"A style that loads a file from elsewhere","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && printf '.x{background:url(https://example.com/t.png)}\\n' > far.css && proofstack --json plan --style far.css -o p.html tests"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"pages don't load files from elsewhere"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && printf '\''.x{background:url(https://example.com/t.png)}\n'\'' > far.css && proofstack --json plan --style far.css -o p.html tests'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"pages don'\''t load files from elsewhere"'
}

# step: SC-7.3 A style given as a URL
# plan: {"id":"SC-7.3","kind":"cli","name":"A style given as a URL","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack --json plan --style https://example.com/s.css -o p.html tests"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"pages never fetch styles"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack --json plan --style https://example.com/s.css -o p.html tests'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"pages never fetch styles"'
}

# step: SC-7.4 A file outside the repo
# plan: {"id":"SC-7.4","kind":"cli","name":"A file outside the repo","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack --json plan --style /etc/os-release -o p.html tests"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"must be a .css file inside the repo"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack --json plan --style /etc/os-release -o p.html tests'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"must be a .css file inside the repo"'
}

ps_run step_1 'SC-7.1' 0 0 || exit 1
ps_run step_2 'SC-7.2' 0 0 || exit 1
ps_run step_3 'SC-7.3' 0 0 || exit 1
ps_run step_4 'SC-7.4' 0 0 || exit 1

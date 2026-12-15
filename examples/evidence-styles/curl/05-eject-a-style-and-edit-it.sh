#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-5 Eject a style and edit it
# plan: {"id":"SC-5","title":"Eject a style and edit it","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-5.1 Eject light, change its page color, render
# plan: {"id":"SC-5.1","kind":"cli","name":"Eject light, change its page color, render","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack style eject light >/dev/null && sed -i 's/--ps-page:#F6F8FA/--ps-page:#FFFDF5/' proofstack-styles/light.css && proofstack plan --style light -o p.html tests && grep -o -- '--ps-page:#FFFDF5' p.html && proofstack --json style eject light"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stdout","op":"contains","value":"--ps-page:#FFFDF5"},{"subject":"stdout","op":"contains","value":"already exists"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack style eject light >/dev/null && sed -i '\''s/--ps-page:#F6F8FA/--ps-page:#FFFDF5/'\'' proofstack-styles/light.css && proofstack plan --style light -o p.html tests && grep -o -- '\''--ps-page:#FFFDF5'\'' p.html && proofstack --json style eject light'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stdout '' contains '"--ps-page:#FFFDF5"'
	ps_expect stdout '' contains '"already exists"'
}

ps_run step_1 'SC-5.1' 0 0 || exit 1

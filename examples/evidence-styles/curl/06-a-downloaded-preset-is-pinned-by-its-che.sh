#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 A downloaded preset is pinned by its checksum
# plan: {"id":"SC-6","title":"A downloaded preset is pinned by its checksum","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Add a preset with the right checksum
# plan: {"id":"SC-6.1","kind":"cli","name":"Add a preset with the right checksum","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && printf ':root{--ps-page:#1B1E23;--ps-text:#E8E6E3}\\n' > night.css && sum=$(sha256sum night.css | cut -d' ' -f1) && proofstack --json style add --name night --sha256 \"$sum\" --use night.css >/dev/null && proofstack plan -o p.html tests && grep -o 'data-style=\"[a-z]*\"' p.html && grep -c \"$sum\" proofstack.config.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"data-style=\"night\""}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && printf '\'':root{--ps-page:#1B1E23;--ps-text:#E8E6E3}\n'\'' > night.css && sum=$(sha256sum night.css | cut -d'\'' '\'' -f1) && proofstack --json style add --name night --sha256 "$sum" --use night.css >/dev/null && proofstack plan -o p.html tests && grep -o '\''data-style="[a-z]*"'\'' p.html && grep -c "$sum" proofstack.config.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"data-style=\"night\""'
}

# step: SC-6.2 A wrong checksum writes nothing
# plan: {"id":"SC-6.2","kind":"cli","name":"A wrong checksum writes nothing","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && printf ':root{--ps-page:#1B1E23}\\n' > night.css && proofstack --json style add --name night --sha256 0000000000000000000000000000000000000000000000000000000000000000 night.css; echo \"exit=$?\"; if [ -e proofstack-styles/night.css ]; then echo written; else echo nothing-written; fi"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"exit=2"},{"subject":"stdout","op":"contains","value":"nothing was written"},{"subject":"stdout","op":"contains","value":"nothing-written"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && printf '\'':root{--ps-page:#1B1E23}\n'\'' > night.css && proofstack --json style add --name night --sha256 0000000000000000000000000000000000000000000000000000000000000000 night.css; echo "exit=$?"; if [ -e proofstack-styles/night.css ]; then echo written; else echo nothing-written; fi'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"exit=2"'
	ps_expect stdout '' contains '"nothing was written"'
	ps_expect stdout '' contains '"nothing-written"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1
ps_run step_2 'SC-6.2' 0 0 || exit 1

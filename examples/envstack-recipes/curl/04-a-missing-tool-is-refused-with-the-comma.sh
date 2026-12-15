#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A missing tool is refused with the command that installs it
# plan: {"id":"SC-4","title":"A missing tool is refused with the command that installs it","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Bring the stack up with no Java to be found
# plan: {"id":"SC-4.1","kind":"cli","name":"Bring the stack up with no Java to be found","cli":{"command":"bash","args":["-c","d=$(mktemp -d); ln -s \"$(command -v envstack)\" \"$d/envstack\"; env -u JAVA_HOME PATH=\"$d\" \"$d/envstack\" up --driver native --file examples/envstack-recipes/stack/envstack.yaml 2>&1; echo \"exit=$?\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"exit=3"},{"subject":"stdout","op":"contains","value":"java isn't installed"},{"subject":"stdout","op":"contains","value":"apt-get install openjdk-17-jre-headless"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'd=$(mktemp -d); ln -s "$(command -v envstack)" "$d/envstack"; env -u JAVA_HOME PATH="$d" "$d/envstack" up --driver native --file examples/envstack-recipes/stack/envstack.yaml 2>&1; echo "exit=$?"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"exit=3"'
	ps_expect stdout '' contains '"java isn'\''t installed"'
	ps_expect stdout '' contains '"apt-get install openjdk-17-jre-headless"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 The page and the PR comment show it
# plan: {"id":"SC-3","title":"The page and the PR comment show it","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Write the evidence page with the mutation result
# plan: {"id":"SC-3.1","kind":"cli","name":"Write the evidence page with the mutation result","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py -o /tmp/mutation-240.json tests/curl >/dev/null && proofstack run --mutation /tmp/mutation-240.json --html /tmp/evidence-240.html tests/curl >/dev/null && cat /tmp/evidence-240.html"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"How strongly the tests prove each requirement"},{"subject":"stdout","op":"contains","value":"REQ-2 is only weakly proven"},{"subject":"stdout","op":"contains","value":"Not caught: REQ-2: loans.py line 6: 42 to 43"},{"subject":"stdout","op":"contains","value":"caught 5 of 5 changes"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py -o /tmp/mutation-240.json tests/curl >/dev/null && proofstack run --mutation /tmp/mutation-240.json --html /tmp/evidence-240.html tests/curl >/dev/null && cat /tmp/evidence-240.html'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"How strongly the tests prove each requirement"'
	ps_expect stdout '' contains '"REQ-2 is only weakly proven"'
	ps_expect stdout '' contains '"Not caught: REQ-2: loans.py line 6: 42 to 43"'
	ps_expect stdout '' contains '"caught 5 of 5 changes"'
}

# step: SC-3.2 Write the PR comment
# plan: {"id":"SC-3.2","kind":"cli","name":"Write the PR comment","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py --markdown /tmp/mutation-240.md tests/curl >/dev/null && cat /tmp/mutation-240.md"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"<!-- proofstack-mutation -->"},{"subject":"stdout","op":"contains","value":"REQ-2 is only weakly proven"},{"subject":"stdout","op":"contains","value":"| REQ-1 | strong | 5 of 5 |"},{"subject":"stdout","op":"contains","value":"| REQ-2 | weak | 0 of 3 |"},{"subject":"stdout","op":"contains","value":"- REQ-2: `loans.py` line 7, `21` to `22`"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py --markdown /tmp/mutation-240.md tests/curl >/dev/null && cat /tmp/mutation-240.md'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"<!-- proofstack-mutation -->"'
	ps_expect stdout '' contains '"REQ-2 is only weakly proven"'
	ps_expect stdout '' contains '"| REQ-1 | strong | 5 of 5 |"'
	ps_expect stdout '' contains '"| REQ-2 | weak | 0 of 3 |"'
	ps_expect stdout '' contains '"- REQ-2: `loans.py` line 7, `21` to `22`"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1

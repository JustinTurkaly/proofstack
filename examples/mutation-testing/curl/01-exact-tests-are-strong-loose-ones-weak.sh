#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Exact tests are strong, loose ones weak
# plan: {"id":"SC-1","title":"Exact tests are strong, loose ones weak","covers":["REQ-1","REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Change the fee and loan code and rerun the tests after each change
# plan: {"id":"SC-1.1","kind":"cli","name":"Change the fee and loan code and rerun the tests after each change","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && proofstack --json mutate --src REQ-1=fees.py --src REQ-2=loans.py tests/curl"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.mutation.status","op":"equals","value":"weak"},{"subject":"json","path":"$.mutation.requirements[0].id","op":"equals","value":"REQ-1"},{"subject":"json","path":"$.mutation.requirements[0].strength","op":"equals","value":"strong"},{"subject":"json","path":"$.mutation.requirements[0].killed","op":"equals","value":5},{"subject":"json","path":"$.mutation.requirements[0].mutants","op":"equals","value":5},{"subject":"json","path":"$.mutation.requirements[1].id","op":"equals","value":"REQ-2"},{"subject":"json","path":"$.mutation.requirements[1].strength","op":"equals","value":"weak"},{"subject":"json","path":"$.mutation.requirements[1].killed","op":"equals","value":0},{"subject":"json","path":"$.mutation.requirements[1].mutants","op":"equals","value":3},{"subject":"json","path":"$.mutation.mutants[5].from","op":"equals","value":"=="},{"subject":"json","path":"$.mutation.mutants[5].to","op":"equals","value":"!="},{"subject":"json","path":"$.mutation.requirements[1].survived[0]","op":"equals","value":"M6"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && proofstack --json mutate --src REQ-1=fees.py --src REQ-2=loans.py tests/curl'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.mutation.status' equals '"weak"'
	ps_expect json '.mutation.requirements[0].id' equals '"REQ-1"'
	ps_expect json '.mutation.requirements[0].strength' equals '"strong"'
	ps_expect json '.mutation.requirements[0].killed' equals '5'
	ps_expect json '.mutation.requirements[0].mutants' equals '5'
	ps_expect json '.mutation.requirements[1].id' equals '"REQ-2"'
	ps_expect json '.mutation.requirements[1].strength' equals '"weak"'
	ps_expect json '.mutation.requirements[1].killed' equals '0'
	ps_expect json '.mutation.requirements[1].mutants' equals '3'
	ps_expect json '.mutation.mutants[5].from' equals '"=="'
	ps_expect json '.mutation.mutants[5].to' equals '"!="'
	ps_expect json '.mutation.requirements[1].survived[0]' equals '"M6"'
}

# step: SC-1.2 The code is as it was afterwards, with no copies left behind
# plan: {"id":"SC-1.2","kind":"cli","name":"The code is as it was afterwards, with no copies left behind","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. \"$d\" && cd \"$d\" && cp fees.py /tmp/fees-240.py && cp loans.py /tmp/loans-240.py && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py tests/curl >/dev/null && cmp fees.py /tmp/fees-240.py && cmp loans.py /tmp/loans-240.py && test ! -e tests/curl/.proofstack/mutate-backup && test ! -e __pycache__ && echo unchanged"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"unchanged"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/mutation-testing/fixtures/library/. "$d" && cd "$d" && cp fees.py /tmp/fees-240.py && cp loans.py /tmp/loans-240.py && proofstack mutate --src REQ-1=fees.py --src REQ-2=loans.py tests/curl >/dev/null && cmp fees.py /tmp/fees-240.py && cmp loans.py /tmp/loans-240.py && test ! -e tests/curl/.proofstack/mutate-backup && test ! -e __pycache__ && echo unchanged'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"unchanged"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1

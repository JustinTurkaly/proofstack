#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Flexible mode lists what moved
# plan: {"id":"SC-1","title":"Flexible mode lists what moved","covers":["REQ-1","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Check the untouched copy on a feature branch
# plan: {"id":"SC-1.1","kind":"cli","name":"Check the untouched copy on a feature branch","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && proofstack --json lock check --root \"$d\" --branch feat/renewals"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.mode","op":"equals","value":"flexible"},{"subject":"json","path":"$.changes","op":"equals","value":[]},{"subject":"json","path":"$.blocked","op":"equals","value":false}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && proofstack --json lock check --root "$d" --branch feat/renewals'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.mode' equals '"flexible"'
	ps_expect json '.changes' equals '[]'
	ps_expect json '.blocked' equals 'false'
}

# step: SC-1.2 Change the late fee and add a requirement on a feature branch
# plan: {"id":"SC-1.2","kind":"cli","name":"Change the late fee and add a requirement on a feature branch","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' \"$d/loans/spec.md\" && proofstack --json lock check --root \"$d\" --branch feat/renewals"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.blocked","op":"equals","value":false},{"subject":"json","path":"$.changes[0].path","op":"equals","value":"loans/spec.md"},{"subject":"json","path":"$.changes[0].change","op":"equals","value":"changed"},{"subject":"json","path":"$.changes[0].requirements_changed","op":"equals","value":["REQ-2"]},{"subject":"json","path":"$.changes[0].requirements_added","op":"equals","value":["REQ-3"]}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' "$d/loans/spec.md" && proofstack --json lock check --root "$d" --branch feat/renewals'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.blocked' equals 'false'
	ps_expect json '.changes[0].path' equals '"loans/spec.md"'
	ps_expect json '.changes[0].change' equals '"changed"'
	ps_expect json '.changes[0].requirements_changed' equals '["REQ-2"]'
	ps_expect json '.changes[0].requirements_added' equals '["REQ-3"]'
}

# step: SC-1.3 The PR comment's section names what moved
# plan: {"id":"SC-1.3","kind":"cli","name":"The PR comment's section names what moved","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' \"$d/loans/spec.md\" && proofstack lock check --root \"$d\" --branch feat/renewals"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"(flexible mode): this PR changes them"},{"subject":"stdout","op":"contains","value":"`loans/spec.md` changed: adds REQ-3; changes REQ-2"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' "$d/loans/spec.md" && proofstack lock check --root "$d" --branch feat/renewals'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"(flexible mode): this PR changes them"'
	ps_expect stdout '' contains '"`loans/spec.md` changed: adds REQ-3; changes REQ-2"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
ps_run step_3 'SC-1.3' 0 0 || exit 1

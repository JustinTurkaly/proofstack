#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A person's approval is fingerprinted
# plan: {"id":"SC-4","title":"A person's approval is fingerprinted","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Approve the changed spec
# plan: {"id":"SC-4.1","kind":"cli","name":"Approve the changed spec","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && cd \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' loans/spec.md && proofstack --json lock approve --by \"Pat Example\" loans/spec.md"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.approved[1].path","op":"equals","value":"loans/spec.md"},{"subject":"json","path":"$.approved[1].approved_by","op":"equals","value":"Pat Example"},{"subject":"json","path":"$.approved[1].sha256","op":"exists"},{"subject":"json","path":"$.approved[0].approved_by","op":"equals","value":"Pat Example"},{"subject":"stdout","op":"contains","value":"\"REQ-3\": "}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && cd "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' loans/spec.md && proofstack --json lock approve --by "Pat Example" loans/spec.md'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.approved[1].path' equals '"loans/spec.md"'
	ps_expect json '.approved[1].approved_by' equals '"Pat Example"'
	ps_expect json '.approved[1].sha256' exists
	ps_expect json '.approved[0].approved_by' equals '"Pat Example"'
	ps_expect stdout '' contains '"\"REQ-3\": "'
}

# step: SC-4.2 An approval with no name is refused
# plan: {"id":"SC-4.2","kind":"cli","name":"An approval with no name is refused","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && cd \"$d\" && proofstack --json lock approve loans/spec.md"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"no approver given"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && cd "$d" && proofstack --json lock approve loans/spec.md'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"no approver given"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1

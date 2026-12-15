#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Strict mode fails until a person approves
# plan: {"id":"SC-2","title":"Strict mode fails until a person approves","covers":["REQ-2","REQ-3","REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 A PR into a release branch changes the spec
# plan: {"id":"SC-2.1","kind":"cli","name":"A PR into a release branch changes the spec","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' \"$d/loans/spec.md\" && proofstack --json lock check --root \"$d\" --branch release/2.0"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.mode","op":"equals","value":"strict"},{"subject":"json","path":"$.blocked","op":"equals","value":true},{"subject":"json","path":"$.changes[0].requirements_changed","op":"equals","value":["REQ-2"]}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' "$d/loans/spec.md" && proofstack --json lock check --root "$d" --branch release/2.0'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.mode' equals '"strict"'
	ps_expect json '.blocked' equals 'true'
	ps_expect json '.changes[0].requirements_changed' equals '["REQ-2"]'
}

# step: SC-2.2 The PR comment's section says it fails
# plan: {"id":"SC-2.2","kind":"cli","name":"The PR comment's section says it fails","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' \"$d/loans/spec.md\" && proofstack lock check --root \"$d\" --branch release/2.0"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"stdout","op":"contains","value":"Strict mode: this PR changes approved specs or plans without a new approval."}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' "$d/loans/spec.md" && proofstack lock check --root "$d" --branch release/2.0'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect stdout '' contains '"Strict mode: this PR changes approved specs or plans without a new approval."'
}

# step: SC-2.3 In production, remove the plan and add a spec
# plan: {"id":"SC-2.3","kind":"cli","name":"In production, remove the plan and add a spec","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && rm \"$d/loans/ir/plan.json\" && mkdir -p \"$d/holds\" && cp \"$d/loans/spec.md\" \"$d/holds/spec.md\" && proofstack --json lock check --root \"$d\" --branch feat/holds --env production"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.mode","op":"equals","value":"strict"},{"subject":"json","path":"$.changes[0].path","op":"equals","value":"holds/spec.md"},{"subject":"json","path":"$.changes[0].change","op":"equals","value":"added"},{"subject":"json","path":"$.changes[0].requirements_added","op":"equals","value":["REQ-1","REQ-2"]},{"subject":"json","path":"$.changes[1].path","op":"equals","value":"loans/ir/plan.json"},{"subject":"json","path":"$.changes[1].change","op":"equals","value":"removed"}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && rm "$d/loans/ir/plan.json" && mkdir -p "$d/holds" && cp "$d/loans/spec.md" "$d/holds/spec.md" && proofstack --json lock check --root "$d" --branch feat/holds --env production'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.mode' equals '"strict"'
	ps_expect json '.changes[0].path' equals '"holds/spec.md"'
	ps_expect json '.changes[0].change' equals '"added"'
	ps_expect json '.changes[0].requirements_added' equals '["REQ-1","REQ-2"]'
	ps_expect json '.changes[1].path' equals '"loans/ir/plan.json"'
	ps_expect json '.changes[1].change' equals '"removed"'
}

# step: SC-2.4 A person's approval lets the release branch pass
# plan: {"id":"SC-2.4","kind":"cli","name":"A person's approval lets the release branch pass","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' \"$d/loans/spec.md\" && proofstack --json lock check --root \"$d\" --branch release/2.0 --approved-by \"Pat Example\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.blocked","op":"equals","value":false},{"subject":"json","path":"$.approved_by","op":"equals","value":"Pat Example"}]}
step_4() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' "$d/loans/spec.md" && proofstack --json lock check --root "$d" --branch release/2.0 --approved-by "Pat Example"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.blocked' equals 'false'
	ps_expect json '.approved_by' equals '"Pat Example"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1
ps_run step_3 'SC-2.3' 0 0 || exit 1
ps_run step_4 'SC-2.4' 0 0 || exit 1

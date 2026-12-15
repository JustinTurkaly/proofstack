#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A PR can't approve its own changes
# plan: {"id":"SC-3","title":"A PR can't approve its own changes","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Re-approve in the PR's own lock, then check against the base branch
# plan: {"id":"SC-3.1","kind":"cli","name":"Re-approve in the PR's own lock, then check against the base branch","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && cd \"$d\" && g=\"git -c user.name=Pat -c user.email=pat@example.com\" && git init -q -b main && $g add -A && $g commit -qm approved && git checkout -qb release/2.0 && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' loans/spec.md && proofstack lock approve --by \"an agent\" loans/spec.md >/dev/null && $g commit -qam \"re-approve\" && proofstack --json lock check --base main"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.blocked","op":"equals","value":true},{"subject":"json","path":"$.branch","op":"equals","value":"release/2.0"},{"subject":"json","path":"$.changes[0].requirements_added","op":"equals","value":["REQ-3"]},{"subject":"json","path":"$.changes[1].path","op":"equals","value":"proofstack.lock.json"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && cd "$d" && g="git -c user.name=Pat -c user.email=pat@example.com" && git init -q -b main && $g add -A && $g commit -qm approved && git checkout -qb release/2.0 && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' loans/spec.md && proofstack lock approve --by "an agent" loans/spec.md >/dev/null && $g commit -qam "re-approve" && proofstack --json lock check --base main'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.blocked' equals 'true'
	ps_expect json '.branch' equals '"release/2.0"'
	ps_expect json '.changes[0].requirements_added' equals '["REQ-3"]'
	ps_expect json '.changes[1].path' equals '"proofstack.lock.json"'
}

# step: SC-3.2 Without the base branch the PR's own lock would pass it
# plan: {"id":"SC-3.2","kind":"cli","name":"Without the base branch the PR's own lock would pass it","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && cd \"$d\" && sed -i -e 's/25 cents a day/50 cents a day/' -e '/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.' loans/spec.md && proofstack lock approve --by \"an agent\" loans/spec.md >/dev/null && proofstack --json lock check --branch release/2.0"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.changes","op":"equals","value":[]}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && cd "$d" && sed -i -e '\''s/25 cents a day/50 cents a day/'\'' -e '\''/REQ-2/a - **REQ-3** When a member renews a book, the system shall add two weeks.'\'' loans/spec.md && proofstack lock approve --by "an agent" loans/spec.md >/dev/null && proofstack --json lock check --branch release/2.0'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.changes' equals '[]'
}

# step: SC-3.3 A PR that only switches the strict lock to flexible still fails
# plan: {"id":"SC-3.3","kind":"cli","name":"A PR that only switches the strict lock to flexible still fails","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. \"$d\" && cd \"$d\" && g=\"git -c user.name=Pat -c user.email=pat@example.com\" && sed -i '0,/\"mode\": \"flexible\"/s//\"mode\": \"strict\"/' proofstack.lock.json && git init -q -b main && $g add -A && $g commit -qm approved && git checkout -qb agent/relax && sed -i '0,/\"mode\": \"strict\"/s//\"mode\": \"flexible\"/' proofstack.lock.json && $g commit -qam relax && proofstack --json lock check --base main --branch main"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"json","path":"$.mode","op":"equals","value":"strict"},{"subject":"json","path":"$.changes","op":"equals","value":[{"path":"proofstack.lock.json","change":"changed"}]}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && cp -r examples/lock-modes/fixtures/repo/. "$d" && cd "$d" && g="git -c user.name=Pat -c user.email=pat@example.com" && sed -i '\''0,/"mode": "flexible"/s//"mode": "strict"/'\'' proofstack.lock.json && git init -q -b main && $g add -A && $g commit -qm approved && git checkout -qb agent/relax && sed -i '\''0,/"mode": "strict"/s//"mode": "flexible"/'\'' proofstack.lock.json && $g commit -qam relax && proofstack --json lock check --base main --branch main'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect json '.mode' equals '"strict"'
	ps_expect json '.changes' equals '[{"path":"proofstack.lock.json","change":"changed"}]'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

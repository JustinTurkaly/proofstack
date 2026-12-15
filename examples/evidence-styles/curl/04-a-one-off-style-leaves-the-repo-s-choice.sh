#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A one-off style leaves the repo's choice alone
# plan: {"id":"SC-4","title":"A one-off style leaves the repo's choice alone","covers":["REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Render one page in the default look in a compact repo
# plan: {"id":"SC-4.1","kind":"cli","name":"Render one page in the default look in a compact repo","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack style use compact >/dev/null && proofstack plan --style default -o p.html tests && if grep -q proofstack-style p.html; then echo overlay; else echo plain; fi && cat proofstack.config.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"plain"},{"subject":"stdout","op":"contains","value":"\"evidence_style\": \"compact\""}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack style use compact >/dev/null && proofstack plan --style default -o p.html tests && if grep -q proofstack-style p.html; then echo overlay; else echo plain; fi && cat proofstack.config.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"plain"'
	ps_expect stdout '' contains '"\"evidence_style\": \"compact\""'
}

# step: SC-4.2 Publish restyles the published copies only
# plan: {"id":"SC-4.2","kind":"cli","name":"Publish restyles the published copies only","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && proofstack plan -o p.html tests && proofstack --json publish --style light --ticket DOCS-1 --site site p.html >/dev/null && grep -o 'data-style=\"[a-z]*\"' site/DOCS-1/plan.html site/DOCS-1/index.html && if grep -q proofstack-style p.html; then echo touched; else echo untouched; fi"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"site/DOCS-1/plan.html:data-style=\"light\""},{"subject":"stdout","op":"contains","value":"site/DOCS-1/index.html:data-style=\"light\""},{"subject":"stdout","op":"contains","value":"untouched"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && proofstack plan -o p.html tests && proofstack --json publish --style light --ticket DOCS-1 --site site p.html >/dev/null && grep -o '\''data-style="[a-z]*"'\'' site/DOCS-1/plan.html site/DOCS-1/index.html && if grep -q proofstack-style p.html; then echo touched; else echo untouched; fi'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"site/DOCS-1/plan.html:data-style=\"light\""'
	ps_expect stdout '' contains '"site/DOCS-1/index.html:data-style=\"light\""'
	ps_expect stdout '' contains '"untouched"'
}

# step: SC-4.3 The Pages workflow takes a style for one run
# plan: {"id":"SC-4.3","kind":"cli","name":"The Pages workflow takes a style for one run","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && mkdir \"$d/.git\" && cp -r examples/lock-modes/curl \"$d/tests\" && cd \"$d\" && cd - >/dev/null && grep -c 'STYLE: .*inputs[.]style' .github/workflows/pages.yml && grep -o -- '--style \"$STYLE\"' .github/workflows/pages.yml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"--style \"$STYLE\""}]}
step_3() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && mkdir "$d/.git" && cp -r examples/lock-modes/curl "$d/tests" && cd "$d" && cd - >/dev/null && grep -c '\''STYLE: .*inputs[.]style'\'' .github/workflows/pages.yml && grep -o -- '\''--style "$STYLE"'\'' .github/workflows/pages.yml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"--style \"$STYLE\""'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
ps_run step_2 'SC-4.2' 0 0 || exit 1
ps_run step_3 'SC-4.3' 0 0 || exit 1

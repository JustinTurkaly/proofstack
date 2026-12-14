#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 A fixture plan round trips and its run shows the output
# plan: {"id":"SC-2","title":"A fixture plan round trips and its run shows the output","covers":["REQ-1","REQ-2","REQ-5"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Emit the fixture to curl and read it back
# plan: {"id":"SC-2.1","kind":"cli","name":"Emit the fixture to curl and read it back","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && proofstack emit --to curl -o \"$d/out\" examples/cli-steps/fixture-ir/plan.json >/dev/null && proofstack --json read \"$d/out\" | jq -S 'del(.. | .source?) | .scenarios' > \"$d/a\" && jq -S 'del(.. | .source?) | .scenarios' examples/cli-steps/fixture-ir/plan.json > \"$d/b\" && diff \"$d/a\" \"$d/b\" && echo same"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"same"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && proofstack emit --to curl -o "$d/out" examples/cli-steps/fixture-ir/plan.json >/dev/null && proofstack --json read "$d/out" | jq -S '\''del(.. | .source?) | .scenarios'\'' > "$d/a" && jq -S '\''del(.. | .source?) | .scenarios'\'' examples/cli-steps/fixture-ir/plan.json > "$d/b" && diff "$d/a" "$d/b" && echo same'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"same"'
}

# step: SC-2.2 Run the fixture with a secret token
# plan: {"id":"SC-2.2","kind":"cli","name":"Run the fixture with a secret token","cli":{"command":"sh","args":["-c","d=$(mktemp -d) && PROOFSTACK_VAR_fixture_token=\"$FIXTURE_TOKEN\" proofstack run -o \"$d/run.json\" --html \"$d/evidence.html\" examples/cli-steps/fixture >/dev/null; jq -c --argjson pages \"$(grep -c \"Output · exit 0\" \"$d/evidence.html\")\" --argjson leaks \"$(cat \"$d/run.json\" \"$d/evidence.html\" | grep -c \"$FIXTURE_TOKEN\")\" '.scenarios[0].steps[0].response + {run: .status, pages: $pages, leaks: $leaks}' \"$d/run.json\""],"env":[{"name":"FIXTURE_TOKEN","value":"{{fixture_token}}"}]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.run","op":"equals","value":"passed"},{"subject":"json","path":"$.exit_code","op":"equals","value":0},{"subject":"json","path":"$.stdout","op":"equals","value":"token is ••••\n"},{"subject":"json","path":"$.stderr","op":"equals","value":"warn\n"},{"subject":"json","path":"$.pages","op":"equals","value":1},{"subject":"json","path":"$.leaks","op":"equals","value":0}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'd=$(mktemp -d) && PROOFSTACK_VAR_fixture_token="$FIXTURE_TOKEN" proofstack run -o "$d/run.json" --html "$d/evidence.html" examples/cli-steps/fixture >/dev/null; jq -c --argjson pages "$(grep -c "Output · exit 0" "$d/evidence.html")" --argjson leaks "$(cat "$d/run.json" "$d/evidence.html" | grep -c "$FIXTURE_TOKEN")" '\''.scenarios[0].steps[0].response + {run: .status, pages: $pages, leaks: $leaks}'\'' "$d/run.json"' \
		--env 'FIXTURE_TOKEN={{fixture_token}}'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.run' equals '"passed"'
	ps_expect json '.exit_code' equals '0'
	ps_expect json '.stdout' equals '"token is ••••\n"'
	ps_expect json '.stderr' equals '"warn\n"'
	ps_expect json '.pages' equals '1'
	ps_expect json '.leaks' equals '0'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
ps_run step_2 'SC-2.2' 0 0 || exit 1

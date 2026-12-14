#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 Without envstack the run goes on as before
# plan: {"id":"SC-4","title":"Without envstack the run goes on as before","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Run a plan with no envstack on PATH
# plan: {"id":"SC-4.1","kind":"cli","name":"Run a plan with no envstack on PATH","covers":["REQ-4"],"cli":{"command":"sh","args":["-c","ps=$(command -v proofstack); es=$(dirname \"$(command -v envstack)\"); p=$(printf %s \"$PATH\" | tr : '\\n' | grep -vx \"$es\" | paste -sd: -); rm -rf /tmp/envstack-ensure-none && cp -r examples/envstack-ensure/fixtures/no-envstack /tmp/envstack-ensure-none && out=$(PATH=\"$p\" \"$ps\" --json run /tmp/envstack-ensure-none 2>/tmp/envstack-ensure-none.err); code=$?; n=$(grep -c 'on PATH, so the tests run against what is up now' /tmp/envstack-ensure-none.err); printf %s \"$out\" | jq --argjson code \"$code\" --argjson notes \"$n\" '{status, summary, code: $code, notes: $notes}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.summary.passed","op":"equals","value":2},{"subject":"json","path":"$.code","op":"equals","value":0},{"subject":"json","path":"$.notes","op":"equals","value":1}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'ps=$(command -v proofstack); es=$(dirname "$(command -v envstack)"); p=$(printf %s "$PATH" | tr : '\''\n'\'' | grep -vx "$es" | paste -sd: -); rm -rf /tmp/envstack-ensure-none && cp -r examples/envstack-ensure/fixtures/no-envstack /tmp/envstack-ensure-none && out=$(PATH="$p" "$ps" --json run /tmp/envstack-ensure-none 2>/tmp/envstack-ensure-none.err); code=$?; n=$(grep -c '\''on PATH, so the tests run against what is up now'\'' /tmp/envstack-ensure-none.err); printf %s "$out" | jq --argjson code "$code" --argjson notes "$n" '\''{status, summary, code: $code, notes: $notes}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.summary.passed' equals '2'
	ps_expect json '.code' equals '0'
	ps_expect json '.notes' equals '1'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1

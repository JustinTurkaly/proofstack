#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A topic narrows the list
# plan: {"id":"SC-3","title":"A topic narrows the list","covers":["REQ-4"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Narrow proofstack explain to replay
# plan: {"id":"SC-3.1","kind":"cli","name":"Narrow proofstack explain to replay","cli":{"command":"bash","args":["-c","set -o pipefail; proofstack explain replay --json | jq -r '.topic, (.count > 0), ([.areas[].capabilities[] | select((.usage + \" \" + .about) | test(\"replay\"; \"i\") | not)] | length)'"]},"expect":[{"subject":"stdout","op":"equals","value":"replay\ntrue\n0\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; proofstack explain replay --json | jq -r '\''.topic, (.count > 0), ([.areas[].capabilities[] | select((.usage + " " + .about) | test("replay"; "i") | not)] | length)'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"replay\ntrue\n0\n"'
}

# step: SC-3.2 Narrow proofstack explain to lock
# plan: {"id":"SC-3.2","kind":"cli","name":"Narrow proofstack explain to lock","cli":{"command":"bash","args":["-c","set -o pipefail; proofstack explain lock --json | jq -r '[.areas[].capabilities[].command] | unique | join(\",\")'"]},"expect":[{"subject":"stdout","op":"equals","value":"explain,lock approve,lock check\n"}]}
step_2() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; proofstack explain lock --json | jq -r '\''[.areas[].capabilities[].command] | unique | join(",")'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect stdout '' equals '"explain,lock approve,lock check\n"'
}

# step: SC-3.3 Ask envstack explain for a topic nothing matches
# plan: {"id":"SC-3.3","kind":"cli","name":"Ask envstack explain for a topic nothing matches","cli":{"command":"envstack","args":["explain","zzz","--json"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"json","path":"$.error.message","op":"equals","value":"nothing matches \"zzz\""},{"subject":"json","path":"$.error.fix","op":"contains","value":"envstack explain with no topic"}]}
step_3() {
	ps_cli 'envstack' \
		--arg 'explain' \
		--arg 'zzz' \
		--arg '--json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect json '.error.message' equals '"nothing matches \"zzz\""'
	ps_expect json '.error.fix' contains '"envstack explain with no topic"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
ps_run step_2 'SC-3.2' 0 0 || exit 1
ps_run step_3 'SC-3.3' 0 0 || exit 1

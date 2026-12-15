#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-4 A dependency with no native block is refused
# plan: {"id":"SC-4","title":"A dependency with no native block is refused","covers":["REQ-7"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-4.1 Ask for the native driver on a stack missing a native block
# plan: {"id":"SC-4.1","kind":"cli","name":"Ask for the native driver on a stack missing a native block","cli":{"command":"envstack","args":["up","--driver","native","--file","examples/envstack-native/stack/partial.yaml"]},"expect":[{"subject":"exit_code","op":"equals","value":2},{"subject":"stderr","op":"contains","value":"--driver native can't run files-init: no native: block"}]}
step_1() {
	ps_cli 'envstack' \
		--arg 'up' \
		--arg '--driver' \
		--arg 'native' \
		--arg '--file' \
		--arg 'examples/envstack-native/stack/partial.yaml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '2'
	ps_expect stderr '' contains '"--driver native can'\''t run files-init: no native: block"'
}

ps_run step_1 'SC-4.1' 0 0 || exit 1
